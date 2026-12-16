#!/usr/bin/env python3
"""AC-GITOPS-15 (formerly AC-NEUT-01) over a GitOps repo's history (adc-cqp.3). Python 3, PyYAML.

  gitops_history.py <git dir> <console path> <first commit (exclusive)> <console commit author>

For every commit after <first commit> on the first-parent line of HEAD, every manifest that the
commit adds or changes under <console path>/ is parsed:
  * outside generated/: a v1 ConfigMap with the annotation console.adc.dev/kind and the label
    console.adc.dev/managed: "true" (AC-GITOPS-10);
  * under generated/: a runtime object of the adapter (label app.kubernetes.io/managed-by:
    adc-runtime-adapter); with owner labels console.adc.dev/owner-kind / -name the owner is a
    console object of the commit's tree (of its parent's tree for a removal);
  * nowhere a Secret.
A commit of the console author that changes generated/ must also change a console object, unless
it is the console's own "init" or "regenerate" commit (start-up, docs/04 §9.5 steps 3 and 5).
Commits of other authors (harness clean-ups) are only checked for Secrets.
Prints one line per problem and a summary; exit 0 if there is none, 1 otherwise, 2 on usage.
"""

import subprocess
import sys

import yaml

SKIP_NAMES = ("README.md", ".gitkeep")


def git(gd, *args):
    return subprocess.run(["git", "--git-dir", gd, *args], check=True, capture_output=True).stdout


def docs(gd, rev, path):
    try:
        raw = git(gd, "show", "%s:%s" % (rev, path))
    except subprocess.CalledProcessError:
        return []
    return [d for d in yaml.safe_load_all(raw) if d is not None]


def console_objects(gd, rev, root):
    """(kind, name) of every console object in the tree of rev."""
    out = set()
    try:
        files = git(gd, "ls-tree", "-r", "--name-only", rev, "--", root + "/").decode().split("\n")
    except subprocess.CalledProcessError:
        return out
    for f in files:
        if not f.endswith(".yaml") or f.startswith(root + "/generated/"):
            continue
        for d in docs(gd, rev, f):
            md = d.get("metadata") or {}
            kind = (md.get("annotations") or {}).get("console.adc.dev/kind")
            name = (md.get("labels") or {}).get("console.adc.dev/name")
            if kind and name:
                out.add((kind, name))
    return out


def main(argv):
    if len(argv) != 5:
        print(__doc__.strip().split("\n")[2], file=sys.stderr)
        return 2
    gd, root, first, author = argv[1:]
    root = root.strip("/")
    commits = git(gd, "rev-list", "--reverse", "--first-parent", "%s..HEAD" % first).decode().split()
    problems = []
    manifests = 0
    trees = {}

    def objects(rev):
        if rev not in trees:
            trees[rev] = console_objects(gd, rev, root)
        return trees[rev]

    for c in commits:
        who, subject = git(gd, "log", "-1", "--format=%an%x00%s", c).decode().rstrip("\n").split("\x00", 1)
        ours = who == author
        changes = git(gd, "diff-tree", "--no-commit-id", "-r", "--name-status", "-M0", c + "^", c, "--", root + "/").decode()
        console_changed = False
        generated = []
        for line in changes.splitlines():
            status, path = line.split("\t", 1)
            if path.rsplit("/", 1)[-1] in SKIP_NAMES:
                continue
            gen = path.startswith(root + "/generated/")
            if gen:
                generated.append((status, path))
            else:
                console_changed = True
            if status == "D":
                continue
            for d in docs(gd, c, path):
                manifests += 1
                where = "%s %s" % (c[:10], path)
                kind = d.get("kind")
                md = d.get("metadata") or {}
                labels = md.get("labels") or {}
                if kind == "Secret":
                    problems.append("%s: a Secret" % where)
                    continue
                if not ours:
                    continue
                if not gen:
                    if d.get("apiVersion") != "v1" or kind != "ConfigMap":
                        problems.append("%s: %s/%s outside generated/, want a v1 ConfigMap" % (where, d.get("apiVersion"), kind))
                    elif not (md.get("annotations") or {}).get("console.adc.dev/kind") or labels.get("console.adc.dev/managed") != "true":
                        problems.append("%s: ConfigMap without the console kind annotation or managed label" % where)
                    continue
                if labels.get("app.kubernetes.io/managed-by") != "adc-runtime-adapter":
                    problems.append("%s: %s under generated/ not labelled managed-by adc-runtime-adapter" % (where, kind))
                ok, on = labels.get("console.adc.dev/owner-kind"), labels.get("console.adc.dev/owner-name")
                if ok and (ok, on) not in objects(c):
                    problems.append("%s: owner %s/%s is no console object of the commit" % (where, ok, on))
        if ours and generated and not console_changed:
            verb = subject.split(" ", 1)[0]
            if verb not in ("init", "regenerate"):
                problems.append("%s %r: changes generated/ without a console object" % (c[:10], subject))
        if ours:
            for status, path in generated:
                if status != "D":
                    continue
                for d in docs(gd, c + "^", path):
                    labels = (d.get("metadata") or {}).get("labels") or {}
                    ok, on = labels.get("console.adc.dev/owner-kind"), labels.get("console.adc.dev/owner-name")
                    if ok and (ok, on) not in objects(c + "^"):
                        problems.append("%s %s: removed, owner %s/%s was no console object" % (c[:10], path, ok, on))
    for p in problems:
        print("AC-GITOPS-15: " + p)
    print("AC-GITOPS-15: %d commits, %d manifests parsed, %d problems" % (len(commits), manifests, len(problems)))
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
