"use strict";

const form = document.querySelector("#ask");
const question = document.querySelector("#question");
const submit = document.querySelector("#submit");
const statusLine = document.querySelector("#status");
const result = document.querySelector("#result");
const thread = document.querySelector("#thread");
const welcome = document.querySelector("#welcome");
const exchange = document.querySelector("#exchange");
const sent = document.querySelector("#sent");
const reset = document.querySelector("#reset");
const readiness = document.querySelector("#readiness");
let ready = false;
let pending = false;

const outcomes = new Map([
  ["answered", "Answered from my records."],
  ["insufficient_evidence", "Not enough evidence."],
  ["clarification_required", "Clarification needed."],
  ["conflicting_evidence", "My sources disagree."],
  ["out_of_scope", "Outside my professional background."],
]);

function text(tag, value) {
  const node = document.createElement(tag);
  node.textContent = value;
  return node;
}

function citation(record) {
  const group = document.createElement("div");
  group.className = "citation";
  const source = record.source === "interview-qa.md" ? "My work notes" : record.source;
  group.append(text("p", `${source} · ${record.section} (${record.id})`));
  const excerpt = document.createElement("details");
  excerpt.append(text("summary", "Full source excerpt"), text("blockquote", record.excerpt));
  group.append(excerpt);
  return group;
}

function render(data, askedQuestion) {
  const outcome = outcomes.get(data.status);
  if (!outcome || typeof data.answer !== "string") throw new Error("Invalid response");
  const view = document.createDocumentFragment();
  const message = text("p", data.answer);
  if (data.status === "insufficient_evidence") {
    const link = text("a", "Contact me directly on WhatsApp.");
    const url = new URL("https://wa.me/6596300302");
    url.searchParams.set("text", askedQuestion);
    link.href = url.href;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    message.append(" ", link);
  }
  view.append(message);
  if (data.status === "answered") {
    const evidence = document.createElement("details");
    evidence.className = "evidence";
    evidence.append(text("summary", `View evidence (${data.citations.length})`));
    const sources = new Map(data.citations.map(c => [c.id, c]));
    for (const claim of data.claims) {
      const section = document.createElement("section");
      section.append(text("h3", claim.text));
      for (const ref of claim.evidence) {
        section.append(text("strong", "Exact quote"), text("blockquote", ref.quote),
          citation(sources.get(ref.id)));
      }
      evidence.append(section);
    }
    view.append(evidence);
  } else if (data.status === "conflicting_evidence") {
    view.append(text("h2", "Conflicting sources"));
    for (const record of data.citations) view.append(citation(record));
  }
  result.replaceChildren(view);
  statusLine.textContent = outcome;
}

function controls() {
  submit.disabled = !ready || pending || !question.value.trim();
  reset.disabled = pending || (exchange.hidden && !question.value);
}

async function checkReadiness() {
  try {
    const response = await fetch("/health", { cache: "no-store" });
    if (response.ok && (await response.json()).status === "ready") {
      ready = true;
      readiness.textContent = "";
      readiness.hidden = true;
      controls();
      return;
    }
    if (response.status !== 503) throw new Error("Unexpected health response");
    readiness.textContent = "Preparing my records. You can type now; Send will unlock when I’m ready.";
  } catch {
    readiness.textContent = "Can’t reach the chat server. Reconnecting…";
  }
  window.setTimeout(checkReadiness, 2000);
}

checkReadiness();

question.addEventListener("input", controls);
question.addEventListener("keydown", event => {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
    event.preventDefault();
    if (!submit.disabled) form.requestSubmit();
  }
});
for (const starter of document.querySelectorAll(".starters button")) {
  starter.addEventListener("click", () => {
    question.value = starter.textContent;
    controls();
    if (ready) form.requestSubmit();
    else question.focus();
  });
}
reset.addEventListener("click", () => {
  form.reset();
  exchange.hidden = true;
  welcome.hidden = false;
  sent.textContent = statusLine.textContent = "";
  result.replaceChildren();
  controls();
  thread.scrollTop = 0;
  question.focus();
});
form.addEventListener("submit", async event => {
  event.preventDefault();
  const value = question.value.trim();
  if (!ready || pending || !value) return;
  pending = true;
  welcome.hidden = true;
  exchange.hidden = false;
  sent.textContent = value;
  result.replaceChildren();
  result.hidden = true;
  statusLine.className = "thinking";
  statusLine.textContent = "Checking my records…";
  question.value = "";
  controls();
  question.focus();
  statusLine.scrollIntoView({ block: "nearest" });
  try {
    const response = await fetch("/api/v1/ask", {
      method: "POST", mode: "same-origin", credentials: "omit", redirect: "error", cache: "no-store",
      headers: { "Content-Type": "application/json" }, body: JSON.stringify({ question: value }),
    });
    if (!response.ok) {
      if (response.status === 503) {
        if (!question.value) question.value = value;
        ready = false;
        readiness.hidden = false;
        checkReadiness();
      }
      statusLine.textContent = response.status === 503 ? "Chat unavailable for this request. Please try again." :
        response.status === 504 ? "Request timed out." :
        response.status < 500 ? "Question not accepted." : "Service error.";
      const error = await response.json().catch(() => null);
      if (typeof error?.answer === "string") result.append(text("p", error.answer));
      return;
    }
    render(await response.json(), value);
  } catch {
    result.replaceChildren();
    statusLine.textContent = "Could not get a response. Please try again.";
  } finally {
    pending = false;
    statusLine.className = "";
    result.hidden = !result.hasChildNodes();
    controls();
  }
});
