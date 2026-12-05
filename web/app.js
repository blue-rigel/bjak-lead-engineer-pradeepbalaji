"use strict";

const form = document.querySelector("#ask");
const question = document.querySelector("#question");
const submit = document.querySelector("#submit");
const statusLine = document.querySelector("#status");
const result = document.querySelector("#result");

const outcomes = new Map([
  ["answered", "Answered from my records."],
  ["insufficient_evidence", "Not enough evidence."],
  ["clarification_required", "Clarification needed."],
  ["conflicting_evidence", "My sources disagree."],
  ["out_of_scope", "Outside the scope of my interview material."],
]);

function text(tag, value) {
  const node = document.createElement(tag);
  node.textContent = value;
  return node;
}

function citation(record) {
  const group = document.createElement("div");
  group.className = "citation";
  group.append(text("p", `${record.source} · ${record.section} (${record.id})`),
    text("strong", "Full excerpt"), text("blockquote", record.excerpt));
  return group;
}

function render(data) {
  const outcome = outcomes.get(data.status);
  if (!outcome || typeof data.answer !== "string") throw new Error("Invalid response");
  const view = document.createDocumentFragment();
  view.append(text("h2", "Answer"), text("p", data.answer));
  if (data.status === "answered") {
    view.append(text("h2", "Evidence by claim"));
    const sources = new Map(data.citations.map(c => [c.id, c]));
    for (const claim of data.claims) {
      const section = document.createElement("section");
      section.append(text("h3", claim.text));
      for (const ref of claim.evidence) {
        section.append(text("strong", "Exact quote"), text("blockquote", ref.quote),
          citation(sources.get(ref.id)));
      }
      view.append(section);
    }
  } else if (data.status === "conflicting_evidence") {
    view.append(text("h2", "Conflicting sources"));
    for (const record of data.citations) view.append(citation(record));
  }
  result.replaceChildren(view);
  statusLine.textContent = outcome;
}

submit.disabled = false;
form.addEventListener("submit", async event => {
  event.preventDefault();
  if (submit.disabled) return;
  result.replaceChildren();
  const value = question.value.trim();
  if (!value) {
    statusLine.textContent = "Enter a question first.";
    question.focus();
    return;
  }
  submit.disabled = true;
  question.readOnly = true;
  statusLine.textContent = "Looking for evidence…";
  try {
    const response = await fetch("/api/v1/ask", {
      method: "POST", mode: "same-origin", credentials: "omit", redirect: "error", cache: "no-store",
      headers: { "Content-Type": "application/json" }, body: JSON.stringify({ question: value }),
    });
    if (!response.ok) {
      statusLine.textContent = response.status === 503 ? "Service unavailable." :
        response.status === 504 ? "Request timed out." :
        response.status < 500 ? "Question not accepted." : "Service error.";
      const error = await response.json().catch(() => null);
      if (typeof error?.answer === "string") result.append(text("p", error.answer));
      return;
    }
    render(await response.json());
  } catch {
    statusLine.textContent = "Could not get a response from the interview service. Please try again.";
  } finally {
    submit.disabled = false;
    question.readOnly = false;
  }
});
