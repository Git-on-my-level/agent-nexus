import { safeSourceHref } from "$lib/work/presentation.js";
import {
  normalizeOrganizationSlug,
  normalizeWorkspaceSlug,
} from "$lib/workspacePaths.js";

const tokenPattern =
  /https?:\/\/[^\s<>"`]+|\b[a-z0-9_.-]+\/[a-z0-9_.-]+#[0-9]+\b/gi;
const repoRef = /^([a-z0-9_.-]+)\/([a-z0-9_.-]+)#([0-9]+)$/i;
const barePR = /\b(?:pull requests?(?:\s*#\s*|\s+)|prs?\s*#\s*)([0-9]+)\b/gi;
const approval =
  /\b(?:approve|review|merge|ship|sign[ -]off|re[ -]?check|look at|check|accept)\b/i;
const reviewable =
  /\b(?:pull requests?|pr\s*#\s*[0-9]+|[a-z0-9_.-]+\/[a-z0-9_.-]+#[0-9]+|previews?|testflight|builds?|screens?|ui|designs?|mockups?|screenshots?|prototypes?|docs?|documents?|specs?|runbooks?)\b/i;
const kinds = new Set(["pr", "preview", "screenshot", "card", "doc", "link"]);

const array = (value) => (Array.isArray(value) ? value : []);
const text = (value) => (typeof value === "string" ? value.trim() : "");
const isGitHub = (host) => /^(www\.)?github\.com$/i.test(host);
const githubPull = (repo, number) =>
  `https://github.com/${repo}/pull/${number}`;
const validRepo = (owner, repo) =>
  ![owner, repo].some((part) => part === "." || part === "..");

function trimURLToken(token) {
  let previous;
  do {
    previous = token;
    token = token.replace(/[.,;:!?]+$/, "");
    for (const [open, close] of ["()", "[]", "{}"]) {
      if (
        token.endsWith(close) &&
        token.split(close).length > token.split(open).length
      )
        token = token.slice(0, -1);
    }
  } while (token !== previous);
  return token;
}

// Return escaped text and link tokens for Svelte interpolation. Punctuation
// after a URL remains in its original place in the next text token.
export function linkifyReviewText(value) {
  const input = typeof value === "string" ? value : "";
  const tokens = [];
  let offset = 0;
  for (const match of input.matchAll(tokenPattern)) {
    const repo = match[0].match(repoRef);
    const label = repo ? match[0] : trimURLToken(match[0]);
    const href = repo
      ? validRepo(repo[1], repo[2]) &&
        githubPull(`${repo[1]}/${repo[2]}`, repo[3])
      : reviewHref(label);
    if (!href) continue;
    if (match.index > offset)
      tokens.push({ text: input.slice(offset, match.index) });
    tokens.push({ text: label, href });
    offset = match.index + label.length;
  }
  if (offset < input.length) tokens.push({ text: input.slice(offset) });
  return tokens;
}

export function reviewHref(value) {
  const raw = text(value);
  if (/[\\\s\p{Cc}]|%5c/iu.test(raw.split(/[?#]/, 1)[0])) return "";
  if (raw.startsWith("/o/")) {
    try {
      return new URL(raw, "https://workspace.invalid").pathname.startsWith(
        "/o/",
      )
        ? raw
        : "";
    } catch {
      return "";
    }
  }
  // Require an explicit authority and reject even empty credential markers.
  const authority = raw.match(/^https?:\/\/([^/?#]+)/i)?.[1];
  return authority && !authority.includes("@") ? safeSourceHref(raw) : "";
}

function inferKind(url, label) {
  const { hostname: host, pathname: path } = url;
  if (isGitHub(host)) {
    if (/^\/[^/]+\/[^/]+\/pull\/[0-9]+(?:\/|$)/i.test(path)) return "pr";
    if (/^\/[^/]+\/[^/]+\/issues\/[0-9]+(?:\/|$)/i.test(path)) return "link";
  }
  if (/\.(png|jpe?g|gif|webp|avif|svg|bmp|ico)$/i.test(path))
    return "screenshot";
  if (
    /(testflight|preview|vercel|netlify)/i.test(host) ||
    /preview/i.test(label)
  )
    return "preview";
  if (path.includes("/initiatives/") || /^card:/i.test(label)) return "card";
  if (
    /(?:^|[.-])(?:docs?|markdown|gist|notion|drive)(?:[.-]|$)/i.test(host) ||
    /(?:^|\/)(?:docs?|markdown)(?:\/|$)|\.(?:md|markdown|pdf|docx?)$/i.test(
      path,
    )
  )
    return "doc";
  return "link";
}

export function needsReview(ask) {
  const kind = text(ask?.kind).toLowerCase();
  if (
    !["", "ask", "review", "escalate"].includes(kind) ||
    ask?.requestedBy?.kind === "human" ||
    ask?.requester_kind === "human"
  )
    return false;
  return [ask?.title, ask?.recommendation?.action].some((value) =>
    text(value)
      .split(/[\n;?!]/)
      .some((clause) => {
        const verb = approval.exec(clause);
        return (
          verb && reviewable.test(clause.slice(verb.index + verb[0].length))
        );
      }),
  );
}

/** Structured server links, with browser-only derivation for legacy asks. */
export function effectiveReviewLinks(ask, organizationSlug, workspaceSlug) {
  if (!ask) return [];
  const links = new Map();
  const add = (raw, label, kind) => {
    const href = reviewHref(raw);
    if (!href) return;
    const relative = href.startsWith("/o/");
    const url = new URL(href, "https://workspace.invalid");
    const base = relative ? "" : url.origin;
    const key = base + url.pathname.replace(/\/+$/, "") + url.search + url.hash;
    if (links.has(key)) return;
    const title = text(label) || text(raw);
    const chars = Array.from(title);
    links.set(key, {
      url: text(raw),
      label: chars.length > 120 ? chars.slice(0, 119).join("") + "…" : title,
      kind: kinds.has(kind) ? kind : inferKind(url, title),
    });
  };

  for (const link of array(ask.review_links))
    add(link?.url, link?.label, link?.kind);
  if (links.size) return [...links.values()];

  for (const link of array(ask.evidence)) add(link?.url, link?.label);
  const fields = [
    ask.title,
    ask.situation,
    ask.impact,
    ask.recommendation?.action,
    ask.recommendation?.why,
    ask.details,
    ask.body,
  ].map(text);
  const related = array(ask.related_refs);
  const refs = [
    ask.subject_ref || ask.subjectRef || ask.subject?.ref,
    ...related,
  ].filter((ref) => typeof ref === "string");
  const repos = new Map();
  const remember = (owner, repo) => {
    if (!validRepo(owner, repo)) return;
    const name = `${owner}/${repo}`;
    repos.set(name.toLowerCase(), name);
  };
  const captureRepo = (raw) => {
    const href = reviewHref(raw);
    if (!href || href.startsWith("/")) return;
    const url = new URL(href);
    if (!isGitHub(url.hostname)) return;
    const parts = url.pathname.replace(/^\/|\/$/g, "").split("/");
    if (
      /^[a-z0-9_.-]+\/[a-z0-9_.-]+$/i.test(parts.slice(0, 2).join("/")) &&
      (parts.length === 2 || ["pull", "issues"].includes(parts[2]))
    )
      remember(parts[0], parts[1]);
  };
  const addPR = (repo, number) =>
    add(githubPull(repo, number), `PR #${number}`, "pr");

  for (const link of links.values()) captureRepo(link.url);
  for (const ref of refs) {
    if (ref.startsWith("url:")) {
      add(ref.slice(4));
      captureRepo(ref.slice(4));
    }
  }
  for (const field of fields) {
    for (const match of field.matchAll(tokenPattern)) {
      const repo = match[0].match(repoRef);
      if (repo) {
        if (!validRepo(repo[1], repo[2])) continue;
        remember(repo[1], repo[2]);
        addPR(`${repo[1]}/${repo[2]}`, repo[3]);
      } else {
        const href = trimURLToken(match[0]);
        add(href);
        captureRepo(href);
      }
    }
  }
  if (repos.size === 1) {
    const [repo] = repos.values();
    for (const field of fields)
      for (const match of field.replace(tokenPattern, " ").matchAll(barePR))
        addPR(repo, match[1]);
  }
  const org = normalizeOrganizationSlug(organizationSlug);
  const workspace = normalizeWorkspaceSlug(workspaceSlug);
  if (org && workspace) {
    const cards = array(ask.related_cards);
    for (const ref of refs) {
      if (!ref.startsWith("card:") || ref.length === 5) continue;
      const title =
        cards.find((card) => card?.ref === ref)?.title ||
        (ask.subject?.ref === ref && ask.subject.title) ||
        ref;
      add(
        `/o/${org}/w/${workspace}/initiatives/${encodeURIComponent(ref)}`,
        title,
        "card",
      );
    }
  }
  return [...links.values()].slice(0, 8);
}
