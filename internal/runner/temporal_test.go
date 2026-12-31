package runner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"sentinel/internal/incident"
)

func TestWorkflowRetriesAndResumes(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	var calls atomic.Int32
	env.RegisterActivityWithOptions(func(context.Context, string) (incident.Result, error) {
		switch calls.Add(1) {
		case 1:
			return "", errors.New("transient failure")
		case 2:
			return incident.Continue, nil
		case 3:
			return incident.Wait, nil
		default:
			return incident.Done, nil
		}
	}, activity.RegisterOptions{Name: advance})
	env.RegisterDelayedCallback(func() { env.SignalWorkflow(signal, "drill") }, 4*time.Second)
	env.ExecuteWorkflow(Drill, "drill")
	if err := env.GetWorkflowError(); err != nil || !env.IsWorkflowCompleted() || calls.Load() != 4 {
		t.Fatal(err, calls.Load())
	}
}

func TestWorkflowStopsAfterThreeFailures(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	var calls, failures atomic.Int32
	env.RegisterActivityWithOptions(func(context.Context, string) (incident.Result, error) {
		calls.Add(1)
		return "", errors.New("always fails")
	}, activity.RegisterOptions{Name: advance})
	env.RegisterActivityWithOptions(func(context.Context, string) error { failures.Add(1); return nil }, activity.RegisterOptions{Name: fail})
	env.ExecuteWorkflow(Drill, "drill")
	if env.GetWorkflowError() == nil || calls.Load() != 3 || failures.Load() != 1 {
		t.Fatal(calls.Load(), failures.Load())
	}
}
