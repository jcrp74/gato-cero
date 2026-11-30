/**
 * GitHub de mentira, en memoria, con la misma interfaz que GitHubClient.
 * Solo lo usan el servidor local de demostración y las pruebas: el Worker nunca.
 */

import { GitHubError } from "./github.mjs";

export class FakeGitHub {
  constructor({ startIssueId = 148, now } = {}) {
    this.nextId = startIssueId;
    this.now = now || (() => Date.now());
    /** @type {Map<number, any>} */
    this.issues = new Map();
    this.failures = 0;
    this.writes = [];
  }

  mode() {
    return "fake";
  }

  configured() {
    return true;
  }

  _call(op, number) {
    if (this.failures > 0) {
      this.failures -= 1;
      throw new GitHubError(503, op, `/issues/${number ?? ""}`);
    }
  }

  _must(number) {
    const issue = this.issues.get(Number(number));
    if (!issue) throw new GitHubError(404, "GET", `/issues/${number}`);
    return issue;
  }

  _touch(issue) {
    issue.updated_at = new Date(this.now()).toISOString();
  }

  _copy(issue) {
    const { comments, ...rest } = issue;
    return { ...rest, labels: [...rest.labels] };
  }

  async getIssue(number) {
    this._call("getIssue", number);
    return this._copy(this._must(number));
  }

  async listIssues({ since, label = "gato-cero" } = {}) {
    this._call("listIssues");
    return [...this.issues.values()]
      .filter((i) => i.labels.includes(label) && (!since || i.updated_at >= since))
      .map((i) => this._copy(i));
  }

  async createIssue({ title, body, labels }) {
    this._call("createIssue");
    const issue = {
      number: this.nextId++,
      title,
      body,
      labels: [...labels],
      state: "open",
      state_reason: null,
      closed_at: null,
      updated_at: null,
      is_pull_request: false,
      comments: [],
    };
    this._touch(issue);
    this.issues.set(issue.number, issue);
    this.writes.push(["create", issue.number]);
    return this._copy(issue);
  }

  async comment(number, body, author = "gato-cero[bot]") {
    this._call("comment", number);
    const issue = this._must(number);
    issue.comments.push({ author, body, created_at: new Date(this.now()).toISOString() });
    this._touch(issue);
    this.writes.push(["comment", issue.number]);
  }

  async listComments(number) {
    this._call("listComments", number);
    return this._must(number).comments.map((c) => ({ ...c }));
  }

  async addLabels(number, labels) {
    this._call("addLabels", number);
    const issue = this._must(number);
    issue.labels = [...new Set([...issue.labels, ...labels])];
    this._touch(issue);
  }

  async removeLabel(number, name) {
    this._call("removeLabel", number);
    const issue = this._must(number);
    issue.labels = issue.labels.filter((l) => l !== name);
    this._touch(issue);
  }

  async setState(number, state, stateReason) {
    this._call("setState", number);
    const issue = this._must(number);
    issue.state = state;
    issue.state_reason = stateReason || (state === "open" ? "reopened" : "completed");
    issue.closed_at = state === "closed" ? new Date(this.now()).toISOString() : null;
    this._touch(issue);
    this.writes.push([state === "open" ? "reopen" : "close", issue.number]);
  }

  // --- acciones de una persona en la web de GitHub (para demo y pruebas) ---

  humanClose(number, reason = "completed", comment = null, author = "autor-ejemplo") {
    if (comment) this._must(number).comments.push({ author, body: comment, created_at: new Date(this.now()).toISOString() });
    const issue = this._must(number);
    issue.state = "closed";
    issue.state_reason = reason;
    issue.closed_at = new Date(this.now()).toISOString();
    this._touch(issue);
  }

  humanComment(number, body, author = "autor-ejemplo") {
    this._must(number).comments.push({ author, body, created_at: new Date(this.now()).toISOString() });
    this._touch(this._must(number));
  }
}
