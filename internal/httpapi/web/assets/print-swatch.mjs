import { dye } from "./swatch.mjs";

const shortMM = number => Number(number.toFixed(4));

function xml(value) {
  return String(value).replaceAll("&", "&amp;").replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;").replaceAll('"', "&quot;").replaceAll("'", "&#39;");
}

function printCell(cell, x, y, size) {
  const left = shortMM(x), top = shortMM(y);
  const cross = shortMM(x + size / 2), middle = shortMM(y + size / 2);
  const edgeX = shortMM(x + size * .86), edgeY = shortMM(y + size * .86);
  const innerX = shortMM(x + size * .14), innerY = shortMM(y + size * .14);
  const stroke = cell.raised ? "#10271f" : "#ffffff";
  const line = cell.raised ? [cross, innerY, cross, edgeY] : [innerX, middle, edgeX, middle];
  return '<rect x="' + left + '" y="' + top + '" width="' + size +
    '" height="' + size + '" fill="' + dye(cell.color) + '"/>' +
    '<path d="M' + line[0] + " " + line[1] + "L" + line[2] + " " + line[3] +
    '" fill="none" stroke="' + stroke + '" stroke-opacity=".46" stroke-width=".27"/>';
}

function caption(text, x, y, extra = "") {
  return '<text x="' + x + '" y="' + y + '" fill="#1d362a"' + extra + ">" + xml(text) + "</text>";
}

export function swatchSheet(job, proof, size = 2.4) {
  const window = job.window;
  const width = Math.max(108, shortMM(window.width * size + 25));
  const height = shortMM(proof.rows.length * size + 34);
  const left = 13, top = 17;
  const end = window.left + window.width - 1;
  const picture = [];
  const extent = Math.max(1, Math.floor(window.width / 20));
  const interval = Math.max(1, Math.floor(proof.rows.length / 36));
  picture.push(caption("织纹色面与交错校样", left, 8));
  for (let i = 0; i < window.width; i++) {
    if (i % extent === 0 || i === window.width - 1) {
      picture.push(caption(window.left + i, shortMM(left + i * size), 15));
    }
  }
  for (const [rowIndex, row] of proof.rows.entries()) {
    const y = top + rowIndex * size;
    if (rowIndex % interval === 0 || rowIndex === proof.rows.length - 1) {
      picture.push(caption(row.pick, 11, shortMM(y + size), ' text-anchor="end"'));
    }
    for (const [column, cell] of row.cells.entries()) {
      picture.push(printCell(cell, left + column * size, y, size));
    }
  }
  const endPick = window.first_pick + window.picks - 1;
  const marks = "经 " + window.left + " 至 " + end + " · 纬 " + window.first_pick + " 至 " + endPick;
  picture.push(caption(marks, left, height - 10),
    caption("竖线代表经纱浮在正面 · 横线代表纬纱浮在正面", left, height - 5));
  return '<svg xmlns="http://www.w3.org/2000/svg" width="' + width + 'mm" height="' + height +
    'mm" viewBox="0 0 ' + width + " " + height + '"><title>RibbonRelay 织纹校样</title>' +
    '<rect width="100%" height="100%" fill="#fffdf4"/><g font-family="sans-serif" font-size="2.5">' +
    picture.join("") + "</g></svg>\n";
}
