package validate

import (
	"regexp"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

var (
	// originRE: https://host[:port], no path, query, user-info or wildcard
	// (FR-090, DM-INV-19).
	originRE = regexp.MustCompile(`^https://[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`)
	// rulePathRE is a path prefix (docs/05 §3.3).
	rulePathRE = regexp.MustCompile(`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`)
	// headerNameRE is an HTTP token (header or query-parameter name).
	headerNameRE = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`)
	// formatRE: a literal prefix and exactly one {{value}} at the end.
	formatRE = regexp.MustCompile(`^[^{}]*\{\{value\}\}$`)
	// repoURLRE is the GitRepository url (DM-INV-19, docs/00 §20.4, §20.8).
	repoURLRE  = regexp.MustCompile(`^https://[a-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)+$`)
	usernameRE = regexp.MustCompile(`^[^:\s]+$`)
)

var httpMethods = []v1alpha1.HTTPMethod{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE"}

// connection checks DM-INV-17, DM-INV-19 and the CredentialBinding rules
// (per origin, docs/00 §31).
func connection(f *findings, s *v1alpha1.ConnectionSpec) {
	origins := s.Egress.Origins
	if len(origins) == 0 {
		f.add("spec.egress.origins", errs.CodeInvalidSpec, "at least one origin is required")
	}
	names, urls := map[string]bool{}, map[string]bool{}
	for i, o := range origins {
		p := pathIndex("spec.egress.origins", i)
		if !ValidName(o.Name) {
			f.add(p+".name", errs.CodeInvalidSpec, "%q is not a DNS label", o.Name)
		} else if names[o.Name] {
			f.add(p+".name", errs.CodeInvalidSpec, "origin name %q is used twice (DM-INV-17)", o.Name)
		}
		names[o.Name] = true
		if !originRE.MatchString(o.Origin) {
			f.add(p+".origin", errs.CodeInvalidSpec, "%q is not https://host[:port] (DM-INV-19)", o.Origin)
		} else if urls[o.Origin] {
			f.add(p+".origin", errs.CodeInvalidSpec, "origin %q is used twice (DM-INV-17)", o.Origin)
		}
		urls[o.Origin] = true
		ids := map[string]bool{}
		for j, r := range o.Rules {
			rp := pathIndex(p+".rules", j)
			switch {
			case !ValidName(r.ID):
				f.add(rp+".id", errs.CodeInvalidSpec, "rule id %q is missing or not a DNS label", r.ID)
			case ids[r.ID]:
				f.add(rp+".id", errs.CodeInvalidSpec, "rule id %q is used twice in the origin (DM-INV-17)", r.ID)
			}
			ids[r.ID] = true
			switch {
			case !rulePathRE.MatchString(r.Path):
				f.add(rp+".path", errs.CodeInvalidSpec, "path %q must start with / and contain only URL path characters", r.Path)
			case r.Path != "/" && strings.HasSuffix(r.Path, "/"):
				f.add(rp+".path", errs.CodeInvalidSpec, "a path prefix must not end with /")
			}
			if len(r.Methods) == 0 {
				f.add(rp+".methods", errs.CodeInvalidSpec, "at least one method is required")
			}
			seen := map[v1alpha1.HTTPMethod]bool{}
			for k, m := range r.Methods {
				mp := pathIndex(rp+".methods", k)
				enum(f, mp, m, httpMethods...)
				if seen[m] {
					f.add(mp, errs.CodeInvalidSpec, "method %s is listed twice", m)
				}
				seen[m] = true
			}
		}
	}
	for i, o := range origins {
		if o.Credential != nil {
			binding(f, pathIndex("spec.egress.origins", i)+".credential.", o.Credential)
		}
	}
}

// binding checks the CredentialBinding of one origin (docs/00 §31) at
// prefix p ("spec.egress.origins[i].credential.").
func binding(f *findings, p string, b *v1alpha1.CredentialBinding) {
	slot(f, p, errs.CodeCredentialSlotInvalid, b.CredentialRef, b.SecretRef)
	enum(f, p+"in", b.In, "header", "query")
	if !headerNameRE.MatchString(b.Name) {
		f.add(p+"name", errs.CodeInvalidSpec, "%q is not a header or parameter name", b.Name)
	}
	switch {
	case !formatRE.MatchString(b.Format):
		f.add(p+"format", errs.CodeInvalidSpec, "format must end with exactly one {{value}}")
	case b.In == "query" && b.Format != "{{value}}":
		// agentgateway queryParameter has no prefix (docs/09 A-56, SP-19).
		f.add(p+"format", errs.CodeInvalidSpec, "format must be exactly {{value}} for in: query")
	}
}

// gitRepository checks DM-INV-19 and DM-INV-45.
func gitRepository(f *findings, s *v1alpha1.GitRepositorySpec) {
	if !repoURLRE.MatchString(s.URL) {
		f.add("spec.url", errs.CodeInvalidSpec, "%q is not https://host[:port]/<path> without userinfo, query, fragment or trailing / (DM-INV-19)", s.URL)
	}
	a := s.Auth
	if a == nil {
		return
	}
	slot(f, "spec.auth.", errs.CodeCredentialSlotInvalid, a.CredentialRef, a.SecretRef)
	enum(f, "spec.auth.scheme", a.Scheme, "basic", "bearer", "header")
	switch {
	case a.Scheme == "basic" && a.Username == "":
		f.add("spec.auth.username", errs.CodeInvalidSpec, "required for scheme basic")
	case a.Scheme != "basic" && a.Username != "":
		f.add("spec.auth.username", errs.CodeInvalidSpec, "only for scheme basic")
	case a.Username != "" && !usernameRE.MatchString(a.Username):
		f.add("spec.auth.username", errs.CodeInvalidSpec, "must not contain ':' or white space")
	}
	switch {
	case a.Scheme == "header" && a.HeaderName == "":
		f.add("spec.auth.headerName", errs.CodeInvalidSpec, "required for scheme header")
	case a.Scheme != "header" && a.HeaderName != "":
		f.add("spec.auth.headerName", errs.CodeInvalidSpec, "only for scheme header")
	case a.HeaderName != "" && !headerNameRE.MatchString(a.HeaderName):
		f.add("spec.auth.headerName", errs.CodeInvalidSpec, "%q is not a header name", a.HeaderName)
	}
	switch {
	case a.Format != "" && a.Scheme != "header":
		f.add("spec.auth.format", errs.CodeInvalidSpec, "format only for scheme header")
	case a.Format != "" && !formatRE.MatchString(a.Format):
		f.add("spec.auth.format", errs.CodeInvalidSpec, "format must end with exactly one {{value}}")
	}
}

// worker checks the chain items and that each reference list is unique by
// id (listMapKey id; DM-INV-38 for endpointRefs).
func worker(f *findings, s *v1alpha1.WorkerSpec) {
	for i, item := range s.SystemPrompt {
		p := pathIndex("spec.systemPrompt", i)
		switch {
		case (item.PromptRef == nil) == (item.Text == nil):
			f.add(p, errs.CodeInvalidSpec, "exactly one of promptRef or text")
		case item.Text != nil && *item.Text == "":
			f.add(p+".text", errs.CodeInvalidSpec, "must not be empty")
		}
		localRef(f, p+".promptRef", item.PromptRef)
	}
	for _, l := range []struct {
		path string
		refs []v1alpha1.WorkerRef
	}{
		{"spec.modelRefs", s.ModelRefs},
		{"spec.connectionRefs", s.ConnectionRefs},
		{"spec.gitRepositoryRefs", s.GitRepositoryRefs},
		{"spec.endpointRefs", s.EndpointRefs},
	} {
		seen := map[string]bool{}
		for i, r := range l.refs {
			p := pathIndex(l.path, i)
			localRef(f, p, &r.LocalObjectRef)
			if seen[r.ID] {
				f.add(p+".id", errs.CodeInvalidSpec, "listed twice")
			}
			seen[r.ID] = true
			switch {
			case r.FilterTo == "":
			case l.path != "spec.gitRepositoryRefs":
				f.add(p+".filterTo", errs.CodeInvalidSpec, "only GitRepository references have filterTo")
			case !validFilterPath(r.FilterTo):
				f.add(p+".filterTo", errs.CodeInvalidSpec, "must be a repository path: segments separated by \"/\", no leading or trailing \"/\", no empty, \".\" or \"..\" segment, at most 1024 characters")
			}
		}
	}
}

// validFilterPath reports whether p is a Worker gitRepositoryRefs filterTo
// (bead adc-eye.1): "/"-separated segments, none empty, "." or "..", no
// leading or trailing "/", no control character, at most 1024 bytes.
func validFilterPath(p string) bool {
	if p == "" || len(p) > 1024 {
		return false
	}
	for _, c := range p {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
