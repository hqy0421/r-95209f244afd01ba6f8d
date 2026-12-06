export function make(tag, value, attrs = {}) {
  const el = document.createElement(tag);
  if (value !== undefined && value !== null) el.textContent = value;
  for (const [key, entry] of Object.entries(attrs)) el.setAttribute(key, entry);
  return el;
}

export const byId = id => document.getElementById(id);
export const numbers = value => value ?? [];
export const dimensions = value => new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 3 }).format(value);
export const displayDate = time => new Date(time).toLocaleString("zh-CN");

export function button(content, action) {
  const control = make("button", content, { type: "button" });
  control.addEventListener("click", action);
  return control;
}

export function status(id, content, error = false) {
  const root = byId(id + "-status");
  root.textContent = content;
  root.dataset.error = String(error);
}

export function clear(id) {
  status(id, "");
}

export function commandStatus(id, error) {
  status(id, error.message, true);
}

export async function request(path, payload, parse = "json") {
  const args = payload === undefined ? {} : {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  };
  const response = await fetch(path, args);
  if (!response.ok) {
    const problem = await response.json().catch(() => ({}));
    const error = new Error(problem.error ?? "服务返回 " + response.status);
    error.status = response.status;
    throw error;
  }
  return response[parse]();
}

export function actions(...content) {
  const section = make("div", null, { class: "actions" });
  section.append(...content);
  return section;
}

export function metric(key, value) {
  const result = make("div", null, { class: "metric" });
  result.append(make("span", key), make("strong", value));
  return result;
}

export function metrics(...items) {
  const region = make("div", null, { class: "metrics" });
  region.append(...items);
  return region;
}

export function table(headings, items) {
  const outer = make("div", null, { class: "table-scroll" });
  const result = make("table");
  const row = result.createTHead().insertRow();
  for (const label of headings) row.append(make("th", label, { scope: "col" }));
  const body = result.createTBody();
  for (const list of items) {
    const row = body.insertRow();
    for (const content of list) {
      const cell = row.insertCell();
      if (content instanceof Node) cell.append(content);
      else cell.textContent = content ?? "—";
    }
  }
  outer.append(result);
  return outer;
}

export function download(blob, name) {
  const url = URL.createObjectURL(blob);
  const link = make("a", null, { href: url, download: name });
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1_000);
}

export function saveJSON(value, name) {
  download(new Blob([JSON.stringify(value, null, 2) + "\n"], { type: "application/json" }), name);
}

export function selectValue(form, name) {
  return form.elements.namedItem(name).value;
}

export function numberValue(form, name) {
  return form.elements.namedItem(name).valueAsNumber;
}

export function readInput(form, names) {
  return Object.fromEntries(names.map(name => [name, numberValue(form, name)]));
}

export function sideText(value) {
  return value === "left" ? "左" : "右";
}
