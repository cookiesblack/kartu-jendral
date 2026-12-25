import "@fontsource-variable/saira/wdth.css";
import "./styles.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { connect, loadTerms } from "./net";

connect();
loadTerms().catch(() => {}); // layar ketentuan punya tombol coba lagi
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
