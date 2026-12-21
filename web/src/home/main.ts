import "./home.css";

// In production the markup is prerendered into the page; the dev server serves the bare home.html, so render it there.
if (import.meta.env.DEV) await import("./dev");

// Back from the sign-in, the browser may show the page as it left it: signed in, / is the app.
addEventListener("pageshow", (e) => {
  if (e.persisted) location.reload();
});
