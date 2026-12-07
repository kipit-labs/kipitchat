/** Rings, two notes every 2.5 s, until the function returned is called. Silent where the browser plays nothing before
 * the page was touched. */
export function ring(): () => void {
  const ctx = new AudioContext();
  const notes = () => {
    for (const [after, hz] of [[0, 660], [0.35, 880]]) {
      const at = ctx.currentTime + after;
      const note = ctx.createOscillator();
      const volume = ctx.createGain();
      note.frequency.value = hz;
      volume.gain.setValueAtTime(0.15, at);
      volume.gain.exponentialRampToValueAtTime(0.001, at + 0.3);
      note.connect(volume).connect(ctx.destination);
      note.start(at);
      note.stop(at + 0.3);
    }
  };
  const timer = setInterval(() => ctx.state === "running" && notes(), 2500);
  ctx.resume().then(notes, () => {}); // refused once closed
  return () => {
    clearInterval(timer);
    void ctx.close();
  };
}
