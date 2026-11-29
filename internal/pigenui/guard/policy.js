import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const GUARD_VERSION = "1";

const UNICODE_SPACES = /[\u00A0\u2000-\u200A\u202F\u205F\u3000]/g;

export function asPiReadsIt(target) {
  let normalized = target.replace(UNICODE_SPACES, " ");
  if (normalized.startsWith("@")) {
    normalized = normalized.slice(1);
  }
  if (normalized === "~") {
    return os.homedir();
  }
  if (normalized.startsWith("~/") || (process.platform === "win32" && normalized.startsWith("~\\"))) {
    return path.join(os.homedir(), normalized.slice(2));
  }
  if (/^file:\/\//.test(normalized)) {
    return fileURLToPath(normalized);
  }
  return normalized;
}

export function canonical(target) {
  let resolved = path.resolve(target);
  const rest = [];
  for (;;) {
    try {
      return path.join(fs.realpathSync.native(resolved), ...rest);
    } catch {
      const parent = path.dirname(resolved);
      if (parent === resolved) {
        return path.join(resolved, ...rest);
      }
      rest.unshift(path.basename(resolved));
      resolved = parent;
    }
  }
}

export function isInside(root, target) {
  const relative = path.relative(root, target);
  return relative === "" || (!relative.startsWith("..") && !path.isAbsolute(relative));
}

export function blockedReason(toolName, input, allowed) {
  if (!allowed || !allowed.root) {
    return "This run has no allowed folder, so no tool may run.";
  }
  if (toolName !== "read" && toolName !== "write" && toolName !== "edit") {
    return "A reading view may only read its folder and write out.json.";
  }
  const target = input && typeof input.path === "string" ? input.path : "";
  if (target === "") {
    return "This tool call names no file, so it was blocked.";
  }
  let resolved;
  try {
    resolved = canonical(asPiReadsIt(target));
  } catch {
    return "This tool call names a path the guard cannot read, so it was blocked.";
  }
  if (toolName === "read") {
    if (isInside(canonical(allowed.root), resolved)) {
      return "";
    }
    return "A reading view may only read files inside its own folder.";
  }
  if (toolName === "write" || toolName === "edit") {
    if (allowed.out && resolved === canonical(allowed.out) && isInside(canonical(allowed.root), resolved)) {
      return "";
    }
    return "A reading view may only write out.json.";
  }
  return "A reading view may only read its folder and write out.json.";
}
