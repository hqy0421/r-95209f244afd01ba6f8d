import { make, numbers, sideText, table } from "./widgets.mjs";

const known = {
  indigo: "#283867", linen: "#f5e1b0", rust: "#b45037", sand: "#ccab71", moss: "#657349",
  scarlet: "#a32141", lilac: "#9f88ac", slate: "#576a86", cream: "#eee6d0", teal: "#368487",
};
const shades = ["#b37875", "#728b9b", "#caa86f", "#458c80", "#906894", "#88a05a", "#ce7f58", "#797784"];

export function dye(name) {
  const key = String(name).toLowerCase();
  if (Object.hasOwn(known, key)) return known[key];
  let index = 0;
  for (const item of key) index = (index * 31 + item.codePointAt(0)) >>> 0;
  return shades[index % shades.length];
}

export function chip(name) {
  const item = make("span", null, { class: "dye" });
  const tile = make("span", null, { class: "sample-dye", "aria-hidden": "true" });
  tile.style.backgroundColor = dye(name);
  item.append(tile, name);
  return item;
}

function matrixCanvas(rows, window) {
  const scale = Math.max(2, Math.min(24, Math.floor(840 / window.width)));
  const result = make("canvas", null, {
    width: window.width * scale,
    height: rows.length * scale,
    "aria-label": "校样织纹色面",
  });
  const ctx = result.getContext("2d");
  for (const [y, row] of rows.entries()) {
    for (const [x, cell] of row.cells.entries()) {
      ctx.fillStyle = dye(cell.color);
      ctx.fillRect(x * scale, y * scale, scale, scale);
      if (scale >= 8) {
        ctx.strokeStyle = cell.raised ? "#141d2154" : "#fffdf57a";
        ctx.beginPath();
        if (cell.raised) {
          ctx.moveTo(x * scale + scale / 2, y * scale + 2);
          ctx.lineTo(x * scale + scale / 2, (y + 1) * scale - 2);
        } else {
          ctx.moveTo(x * scale + 2, y * scale + scale / 2);
          ctx.lineTo((x + 1) * scale - 2, y * scale + scale / 2);
        }
        ctx.stroke();
      }
    }
  }
  return result;
}

export function miniature(replayed, window, examine) {
  const widget = make("figure", null, { class: "swatch" });
  if (!replayed.length) {
    widget.append(make("figcaption", "还没有实际织纹。"));
    return widget;
  }
  const top = make("div", null, { class: "swatch-guide" });
  top.append(make("span", "经 " + window.left), make("span", "经 " + (window.left + window.width - 1)));
  const wrap = make("div", null, { class: "swatch-canvas" });
  const canvas = matrixCanvas(replayed, window);
  wrap.append(canvas);
  const caption = make("figcaption", "纬 " + replayed[0].pick + " 至 " + replayed.at(-1).pick);
  widget.append(top, wrap, caption);
  const legend = make("div", null, { class: "swatch-legend" });
  const colors = new Set(replayed.flatMap(row => row.cells.map(cell => cell.color)));
  legend.append(...[...colors].map(chip));
  widget.append(legend);
  if (examine) {
    canvas.addEventListener("click", event => {
      const box = canvas.getBoundingClientRect();
      const at = Math.floor((event.clientX - box.left) * window.width / box.width);
      const py = Math.floor((event.clientY - box.top) * replayed.length / box.height);
      if (replayed[py]?.cells[at]) examine(window.left + at, replayed[py].pick, replayed[py].cells[at]);
    });
  }
  return widget;
}

export function listFloats(objects, title) {
  const figure = make("details", null, { class: "report-list" });
  const rows = numbers(objects);
  figure.append(make("summary", title + " · " + rows.length + " 条"));
  if (!rows.length) {
    figure.append(make("p", "当前没有超过设定长度的浮线。"));
    return figure;
  }
  const entries = rows.map(row => [
    row.end, row.first_pick, row.last_pick, row.last_pick - row.first_pick + 1,
    row.face === "front" ? "正面" : row.face === "back" ? "背面" : row.face,
    row.open ? "延续中" : "已闭合",
  ]);
  figure.append(table(["经号", "起始纬", "末道纬", "连续道数", "所在面", "状态"], entries));
  return figure;
}

export function listSteps(steps) {
  const values = numbers(steps);
  return table(["纬号", "纬纱", "起梭", "收梭", "抬经", "降经"], values.map(step => [
    step.pick, chip(step.weft), sideText(step.from), sideText(step.to),
    step.raise.join("、") || "无", step.lower.join("、") || "无",
  ]));
}
