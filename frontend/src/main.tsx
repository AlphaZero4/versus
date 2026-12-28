import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter, HashRouter } from "react-router-dom";
import App from "./App";
import { PUBLIC_SITE } from "./lib/site";
import "./index.css";

const Router = PUBLIC_SITE ? HashRouter : BrowserRouter; // GitHub Pages cannot answer deep links

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <Router>
      <App />
    </Router>
  </React.StrictMode>,
);
