package investigate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Ollama only talks to an installed model on the IPv4 loopback interface.
// There are no prompt fields supplied by a user or pulled from the workspace.
type Ollama struct {
	port  int
	model string
	http  *http.Client
}

func LocalModel(ctx context.Context, port int, name string) (*Ollama, error) {
	if port < 1 || port > 65535 || name == "" || strings.Contains(strings.ToLower(name), "cloud") {
		return nil, errors.New("expected a local model and port")
	}
	if !strings.Contains(name, ":") {
		name += ":latest"
	}
	m := &Ollama{port: port, model: name, http: &http.Client{
		Transport:     &http.Transport{IdleConnTimeout: time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       70 * time.Second,
	}}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var list struct {
		Models []struct {
			Name        string
			Size        int64
			RemoteModel string `json:"remote_model"`
		}
	}
	if err := m.exchange(ctx, "/api/tags", nil, &list); err != nil {
		return nil, err
	}
	for _, model := range list.Models {
		if model.Name == name && model.Size > 0 && model.RemoteModel == "" {
			return m, nil
		}
	}
	return nil, errors.New("model not installed locally")
}

func (m *Ollama) Name() string { return m.model }

func (m *Ollama) exchange(ctx context.Context, path string, body any, out any) error {
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("http://127.0.0.1:%d%s", m.port, path), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("local inference HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

func (m *Ollama) generate(ctx context.Context, prompt string, schema string, maxTokens int, out any) error {
	body := map[string]any{"model": m.model, "stream": false, "keep_alive": "5m", "prompt": prompt, "format": json.RawMessage(schema),
		"options": map[string]any{"temperature": 0, "num_ctx": 2048, "num_predict": maxTokens, "seed": 17}}
	var response struct {
		Response string
		Done     bool
	}
	if err := m.exchange(ctx, "/api/generate", body, &response); err != nil {
		return err
	}
	if !response.Done {
		return errors.New("incomplete response")
	}
	d := json.NewDecoder(strings.NewReader(response.Response))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

const toolSchema = `{"type":"object","properties":{"observation":{"type":"string"},"tool":{"type":"string","enum":["trace_failures","check_workers","compare_release"]}},"required":["observation","tool"],"additionalProperties":false}`

// Use aggregate observations for triage. The identities of failing services,
// release comparison and possible remedies stay out of this first request.
func alert(w Window) string {
	var statuses []string
	for _, sig := range w.Signals {
		statuses = append(statuses, fmt.Sprintf("HTTP %d", sig.Code))
	}
	slices.Sort(statuses)
	statuses = slices.Compact(statuses)
	var symptom string
	switch {
	case w.Failed == 0:
		symptom = fmt.Sprintf("All %d requests succeeded.", w.Total)
	case len(statuses) > 1:
		symptom = fmt.Sprintf("Different requests fail in different ways. %d of %d requests fail with %s.", w.Failed, w.Total, strings.Join(statuses, " or "))
	case len(statuses) == 1:
		prefix := "Some requests fail."
		if w.Failed == w.Total {
			prefix = "Every request returns the same error."
		}
		symptom = fmt.Sprintf("%s %d of %d requests return %s.", prefix, w.Failed, w.Total, statuses[0])
	default:
		symptom = fmt.Sprintf("%d of %d requests failed.", w.Failed, w.Total)
	}
	switch {
	case w.Limit == 0:
		return symptom
	case w.Occupied == 0:
		return fmt.Sprintf("%s All %d workers are free.", symptom, w.Limit)
	case w.Occupied == w.Limit:
		return fmt.Sprintf("%s All %d workers are occupied, even after requests complete.", symptom, w.Limit)
	default:
		return fmt.Sprintf("%s %d of %d workers are occupied.", symptom, w.Occupied, w.Limit)
	}
}

func (m *Ollama) Choose(ctx context.Context, w Window) (Tool, error) {
	prompt := fmt.Sprintf(`You are triaging a deployment. Pick the best tool to investigate the following alert.
%s
Tools:
- check_workers: investigate exhausted checkout workers
- compare_release: find out if a rollback would stop a uniform failure on all requests
- trace_failures: localize partial or mixed failures
Return your JSON object with the most important symptom first and the relevant tool second.`, alert(w))
	// The model names the symptom before choosing a tool. Its restatement
	// is discarded. Only measured evidence is presented as an observation.
	var r struct {
		Observation string `json:"observation"`
		Tool        Tool   `json:"tool"`
	}
	if err := m.generate(ctx, prompt, toolSchema, 90, &r); err != nil {
		return "", err
	}
	if strings.TrimSpace(r.Observation) == "" {
		return "", errors.New("missing tool observation")
	}
	return r.Tool, nil
}

const answerSchema = `{"type":"object","properties":{"cause":{"type":"string","enum":["worker_leak","payment_outage","slow_replica","multiple_failures","healthy","inconclusive"]},"reference":{"type":"string","enum":["trace_failures","check_workers","compare_release"]},"summary":{"type":"string"}},"required":["cause","reference","summary"],"additionalProperties":false}`

func (m *Ollama) Assess(ctx context.Context, c Case) (Answer, error) {
	// Keep request counts separate from the number of distinct leaf services.
	// The model never receives the fault label, the policy decision or a fix.
	services := map[string]bool{}
	for _, sig := range c.Live.Signals {
		services[sig.Service] = true
	}
	sample := func(w Window) string {
		b, _ := json.Marshal(w.Signals)
		return fmt.Sprintf("requests=%d, failed_requests=%d, occupied_workers=%d/%d, leaf_errors=%s", w.Total, w.Failed, w.Occupied, w.Limit, b)
	}
	prompt := fmt.Sprintf(`You classify one checkout incident using measured HTTP traces. Choose the category that accounts for ALL distinct failing services. Read the status of the previous release as a control experiment, not a separate failing service.
Categories:
- healthy: zero errors.
- worker_leak: workers_exhausted at checkout, slots full, control succeeds.
- slow_replica: reservation_deadline at inventory replica-b also present in control.
- payment_outage: acquirer_unavailable at payments also present in control.
- multiple_failures: ONLY if the number of distinct failing services is 2 or more. Repeated requests to one service are ONE failure source.
- inconclusive: no category matches.
Available evidence:
trace_failures (current, includes worker counts): %s
compare_release (previous, same dependencies): %s
Number of distinct failing services: %d.
If this number is 2 or more, you MUST select multiple_failures, regardless of which service failed first. A single-service category cannot explain two services.
Return JSON. Cite one tool in reference. In summary, write a single factual sentence under 25 words about the observed evidence. Do not suggest actions.`, sample(c.Live), sample(c.Control), len(services))
	// The worker check can substantiate exhaustion only when failures saw
	// a full pool. Restrict citations separately from the cause vocabulary.
	schema := answerSchema
	if c.Live.Full == 0 {
		schema = strings.Replace(schema, `"check_workers",`, "", 1)
	}
	var a Answer
	if err := m.generate(ctx, prompt, schema, 144, &a); err != nil {
		return a, err
	}
	a.Summary = strings.Join(strings.Fields(a.Summary), " ")
	if !slices.Contains([]Cause{Leak, Acquirer, Replica, Multiple, Clear, Unknown}, a.Cause) || len(a.Summary) < 5 || len(a.Summary) > 400 {
		return a, errors.New("invalid assessment")
	}
	return a, nil
}
