import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./i18n";
import "./style.css";
import App from "./App";
import TracksWindow from "./components/TracksWindow";
import ThemeProvider from "./ThemeProvider";

const tracksOnly = new URLSearchParams(location.search).get("view") === "tracks";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider>{tracksOnly ? <TracksWindow /> : <App />}</ThemeProvider>
  </StrictMode>,
);
