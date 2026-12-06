import { actions, byId, button, commandStatus, displayDate, make, metric, metrics, request, saveJSON,
  selectValue, status, table } from "./widgets.mjs";

function metadata(form) {
  if (!form.reportValidity()) throw new Error("先填写花稿名与经手人。");
  return {
    name: selectValue(form, "name"),
    maker: selectValue(form, "maker"),
    note: selectValue(form, "note"),
    tags: selectValue(form, "tags").split(/[,，]/u).map(value => value.trim()).filter(Boolean),
  };
}

export function libraryDesk(readDraft, useDraft) {
  const form = byId("card-form");
  const search = byId("find-draft");
  const choices = byId("cards");
  const history = byId("history");
  const save = byId("record");
  const edit = byId("edit-meta");
  const archive = byId("change-archive");
  const fresh = byId("fresh-card");
  const heading = byId("card-title");
  let card;
  let looking = 0;
  let choosing = 0;
  let busy = false;

  function buttonState() {
    save.textContent = card ? "把当前织稿存为修订" : "保存当前织稿为新卡";
    archive.textContent = card?.archived ? "恢复使用" : "归档";
    save.disabled = busy || Boolean(card?.archived);
    edit.disabled = archive.disabled = busy || !card;
    fresh.disabled = busy;
  }

  function reset() {
    choosing++;
    card = null;
    form.reset();
    heading.textContent = "新建花稿";
    history.replaceChildren(make("p", "从织稿台保存一份花稿，即可在此积累修订。"));
    buttonState();
  }

  function show(value) {
    card = value;
    const props = { ...value.metadata, tags: value.metadata.tags.join(", "), change: "" };
    for (const [key, value] of Object.entries(props)) form.elements.namedItem(key).value = value;
    heading.textContent = value.metadata.name;
    const stats = metrics(metric("花稿号", value.id), metric("修订记录", value.revisions.length),
      metric("状态", value.archived ? "已归档" : "在用"));
    const entries = value.revisions.slice().reverse().map(row => [
      "第 " + row.number + " 版", displayDate(row.at), row.change || "初稿",
      row.job.window.width + " 经 × " + row.job.window.picks + " 纬",
      actions(button("送往织稿台", () => useDraft(row.job)), button("导出 JSON", () => {
        saveJSON(row.job, value.id + "-r" + row.number + ".json");
      })),
    ]);
    history.replaceChildren(stats, table(["修订", "时间", "改动摘要", "幅面", "操作"], entries));
    buttonState();
  }

  async function load(id) {
    if (busy) return;
    const ticket = ++choosing;
    try {
      const selected = await request("/v1/catalog/" + id);
      if (ticket !== choosing) return;
      show(selected);
      status("library", "已打开花稿“" + selected.metadata.name + "”。");
    } catch (error) {
      if (ticket === choosing) commandStatus("library", error);
    }
  }

  async function refresh() {
    const ticket = ++looking;
    const parameters = new URLSearchParams({
      q: selectValue(search, "query"), tag: selectValue(search, "tag"), view: selectValue(search, "view"),
    });
    try {
      const results = await request("/v1/catalog?" + parameters.toString());
      if (ticket !== looking) return;
      if (!results.length) {
        choices.replaceChildren(make("p", "没有查到匹配的花稿。"));
        return;
      }
      choices.replaceChildren(table(["花稿", "经手人", "标签", "经 × 纬", "修订"], results.map(item => [
        button(item.metadata.name, () => load(item.id)), item.metadata.maker,
        item.metadata.tags.join("、") || "—", item.warp_ends + " × " + item.picks,
        item.latest,
      ])));
    } catch (error) {
      if (ticket === looking) commandStatus("library", error);
    }
  }

  async function mutate(action, outcome) {
    if (busy) return;
    choosing++;
    busy = true;
    buttonState();
    try {
      show(await action());
      status("library", outcome);
      await refresh();
    } catch (error) {
      if (error.status === 409) status("library", "这张花稿已变化。重新打开后核对改动。", true);
      else commandStatus("library", error);
    } finally {
      busy = false;
      buttonState();
    }
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    mutate(() => {
      const job = readDraft();
      const change = selectValue(form, "change");
      if (card) return request("/v1/catalog/" + card.id + "/revision", { job, change, version: card.version });
      return request("/v1/catalog", { job, change, metadata: metadata(form) });
    }, card ? "已保存新一版织稿。" : "已登记花稿。");
  });
  edit.addEventListener("click", () => {
    mutate(() => request("/v1/catalog/" + card.id + "/metadata", {
      version: card.version, metadata: metadata(form), archived: card.archived,
    }), "已更新花稿卡片信息。");
  });
  archive.addEventListener("click", () => {
    if (!card) return;
    mutate(() => request("/v1/catalog/" + card.id + "/metadata", {
      version: card.version, metadata: card.metadata, archived: !card.archived,
    }), card.archived ? "已恢复花稿。" : "已归档花稿。");
  });
  fresh.addEventListener("click", reset);
  search.addEventListener("submit", event => {
    event.preventDefault();
    refresh();
  });
  reset();
  return { refresh };
}
