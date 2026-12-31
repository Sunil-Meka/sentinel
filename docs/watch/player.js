const video = document.querySelector("video")
const chapters = Array.from(document.querySelectorAll("nav a"), (link) => ({
  link,
  time: Number(link.hash.slice(3)),
}))
const start = document.querySelector("#start")
const caption = document.querySelector("#summary")
const track = video.textTracks[0]

// The movie has burned-in captions. Repeat them at a readable size on small screens.
track.mode = "hidden"
function updateCaption() {
  if (!track.cues || video.ended) return
  // At an exact chapter boundary some players report the preceding cue after a seek.
  const t = video.currentTime
  const cue = Array.from(track.cues).find((item) => item.startTime <= t && t < item.endTime)
  if (cue && cue.text !== caption.textContent) caption.textContent = cue.text
}
track.addEventListener("cuechange", updateCaption)

function highlight() {
  updateCaption()
  const current = chapters.filter((item) => item.time <= video.currentTime + 0.01).pop()
  for (const item of chapters) {
    if (item === current) item.link.setAttribute("aria-current", "time")
    else item.link.removeAttribute("aria-current")
  }
}

function play() {
  video.play().catch(() => {
    caption.textContent = "Use the video controls to play, or download the MP4 below."
  })
}
start.hidden = false
start.addEventListener("click", () => {
  play()
  video.focus({ preventScroll: true })
})
video.addEventListener("play", () => {
  start.hidden = true
})
video.addEventListener("timeupdate", highlight)
video.addEventListener("seeked", highlight)
video.addEventListener("ended", () => {
  caption.textContent = "Try the lab to make your own decision in four recorded incidents."
})
for (const { link, time } of chapters) {
  link.addEventListener("click", (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    video.currentTime = time
    play()
    if (video.getBoundingClientRect().top < 0) video.scrollIntoView({ block: "start" })
  })
}
highlight()
