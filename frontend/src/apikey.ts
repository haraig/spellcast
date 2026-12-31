import { Events, Window } from "@wailsio/runtime";
import {
  afterSave,
  currentKey,
  placeholder,
  providerInfo,
  resultKind,
  storeInfo,
  type KeyProvider,
  type ResultPayload,
  type StatePayload,
} from "./keystate";

function payload<T>(event: { data: unknown }): T {
  return (Array.isArray(event.data) ? event.data[0] : event.data) as T;
}

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

export function initAPIKeyView() {
  const form = $<HTMLFormElement>("apikey-form");
  const choice = $("apikey-choice");
  const name = $("apikey-provider");
  const info = $("apikey-info");
  const store = $("apikey-store");
  const input = $<HTMLInputElement>("apikey-input");
  const current = $("apikey-current");
  const message = $("apikey-message");
  const saveBtn = $<HTMLButtonElement>("apikey-save");
  const closeBtn = $<HTMLButtonElement>("apikey-cancel");

  let providers: KeyProvider[] = [];
  let selected = "";
  let closeTimer = 0;

  function setMessage(text: string, kind: "" | "ok" | "error") {
    message.textContent = text;
    message.className = kind;
  }

  function showSelected() {
    const p = providers.find((p) => p.name === selected);
    if (!p) {
      return;
    }
    name.textContent = p.name;
    info.textContent = providerInfo(p);
    info.title = p.baseURL;
    current.textContent = currentKey(p);
    input.placeholder = placeholder(p);
  }

  function select(provider: string) {
    selected = provider;
    input.value = ""; // a key belongs to one provider
    setMessage("", "");
    showSelected();
  }

  // With one provider there is nothing to choose, only its name.
  function showChoice() {
    const several = providers.length > 1;
    choice.hidden = !several;
    name.hidden = several;
    choice.replaceChildren(
      ...providers.map((p) => {
        const radio = document.createElement("input");
        radio.type = "radio";
        radio.name = "provider";
        radio.checked = p.name === selected;
        radio.addEventListener("change", () => select(p.name));
        const label = document.createElement("label");
        label.append(radio, ` ${p.name}`);
        return label;
      }),
    );
  }

  function setBusy(busy: boolean) {
    saveBtn.disabled = busy;
    choice.querySelectorAll("input").forEach((r) => (r.disabled = busy));
  }

  Events.On("apikey:state", (e) => {
    const state = payload<StatePayload>(e);
    window.clearTimeout(closeTimer);
    providers = state.providers;
    store.textContent = storeInfo(state.store);
    select(state.selected);
    showChoice();
    setBusy(false);
    input.focus();
  });

  Events.On("apikey:result", (e) => {
    const result = payload<ResultPayload>(e);
    setMessage(result.message, resultKind(result));
    setBusy(false);
    if (result.saved) {
      input.value = ""; // do not keep the key around
      providers = afterSave(providers, result);
      showSelected();
    }
    if (result.verified) {
      closeTimer = window.setTimeout(() => void Window.Close(), 1200);
    }
  });

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const key = input.value.trim();
    if (key === "") {
      setMessage("Enter a key first.", "error");
      return;
    }
    setBusy(true);
    setMessage("Checking the key…", "");
    void Events.Emit("apikey:save", { provider: selected, key });
  });

  closeBtn.addEventListener("click", () => void Window.Close());
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      void Window.Close();
    }
  });
}
