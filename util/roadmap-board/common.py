"""Shared by snapshot and apply: reading the release structure from bd.

A release is an open epic with the labels 'release' and 'v0.N'. Its title is
'Release 0.N (roadmap)', optionally followed by ': <descriptive name>'. Its hidden children
(the consistency check and a tag bead) are placed by version, not shown as cards.
"""
import json
import re
import subprocess

FIXED = [("backlog", "Backlog"), ("future", "Possible future development"), ("todo", "todo")]
TITLE_RE = re.compile(r"^Release (0\.\d+)( \(roadmap\))?(?:: (.*))?$")
HIDDEN_RE = re.compile(r"consistency and completeness check|^Tag and release")
LABEL_RE = re.compile(r"^v0\.(\d+)$")


def bd_json(*args):
    out = subprocess.run(["bd", *args, "--json"], check=True, capture_output=True, text=True).stdout
    return json.loads(out or "[]") or []


def version_of(epic):
    for label in epic.get("labels") or []:
        m = LABEL_RE.match(label)
        if m:
            return int(m.group(1))
    return None


def name_of(title):
    m = TITLE_RE.match(title)
    return (m.group(3) or "") if m else ""


def release_title(version, name, old_title=None):
    """'Release 0.N (roadmap): name'; keeps the ' (roadmap)' marker of the old title, if any."""
    marker = " (roadmap)"
    if old_title is not None:
        m = TITLE_RE.match(old_title)
        marker = (m.group(2) or "") if m else ""
    return f"Release 0.{version}{marker}" + (f": {name}" if name else "")


def open_releases():
    """Open release epics sorted by version: [(minor, epic)]."""
    out = []
    for e in bd_json("list", "--label", "release", "--limit", "0"):
        if e.get("issue_type") == "epic" and e.get("status") != "closed" and version_of(e) is not None:
            out.append((version_of(e), e))
    return sorted(out, key=lambda x: x[0])


def fixed_epics():
    """[(label, display, epic)] for the epics labelled backlog, future, todo (first open one each)."""
    out = []
    for label, display in FIXED:
        es = [e for e in bd_json("list", "--label", label, "--limit", "0")
              if e.get("issue_type") == "epic" and e.get("status") != "closed"]
        if es:
            out.append((label, display, sorted(es, key=lambda e: e["id"])[0]))
    return out


def children(epic_id):
    return [c for c in bd_json("list", "--parent", epic_id, "--limit", "0") if c.get("status") != "closed"]
