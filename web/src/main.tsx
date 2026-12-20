import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { AppStateProvider } from "./state";
import { PrivacyProvider } from "./privacy";
import { ToastProvider } from "./components/ui";
import { I18nProvider, prepareI18n } from "./i18n";
import "./index.css";
import { applyAccent, applyTheme, getAccent, getTheme } from "./theme";

applyTheme(getTheme());
applyAccent(getAccent());

void prepareI18n().then((initial) => {
  ReactDOM.createRoot(document.getElementById("root")!).render(
    <React.StrictMode>
      <I18nProvider initial={initial}>
        <ToastProvider>
          <AppStateProvider>
            <PrivacyProvider>
              <App />
            </PrivacyProvider>
          </AppStateProvider>
        </ToastProvider>
      </I18nProvider>
    </React.StrictMode>,
  );
});
