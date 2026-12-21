import { createRoot } from "react-dom/client";

import { HomePage } from "./HomePage";

// http://localhost:5173/home.html?lang=fr&open
const q = new URLSearchParams(location.search);
createRoot(document.getElementById("home")!).render(<HomePage lang={q.get("lang") === "fr" ? "fr" : "en"} open={q.has("open")} />);
