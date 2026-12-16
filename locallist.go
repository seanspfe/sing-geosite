package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// This file implements a loader for the v2fly domain-list-community text
// format (the same format used by the upstream data directory). Each file in
// the data directory is one tag; the file name is the tag name.
//
// Supported line syntax, identical to upstream v2fly/domain-list-community:
//
//	# comment
//	example.com              -> domain (matches example.com and all subdomains)
//	full:example.com         -> exact match only
//	keyword:example          -> substring match
//	regexp:^ad\.example\.com$-> regexp match
//	include:other-tag        -> include another tag
//	include:other-tag @cn    -> include entries carrying attribute @cn
//	include:other-tag @-cn   -> include entries without attribute @cn
//	example.com @ads         -> entry with attribute @ads
//	example.com &AFFILIATION -> also add entry to tag AFFILIATION
//
// Unknown include targets are skipped with a warning so a list can reference
// tags that are not (yet) part of this repository.

const (
	localRuleTypeDomain  = "domain"
	localRuleTypeFull    = "full"
	localRuleTypeKeyword = "keyword"
	localRuleTypeRegexp  = "regexp"
	localRuleTypeInclude = "include"
)

type localEntry struct {
	typ   string
	value string
	attrs []string
}

func (e *localEntry) key() string {
	return e.typ + ":" + e.value + ":" + strings.Join(e.attrs, ",")
}

type localInclusion struct {
	source    string
	mustAttrs []string
	banAttrs  []string
}

type localList struct {
	entries    []*localEntry
	inclusions []*localInclusion
	resolving  bool
	resolved   bool
	final      []*localEntry
}

func getOrCreateLocalList(lists map[string]*localList, name string) *localList {
	ll, ok := lists[name]
	if !ok {
		ll = &localList{}
		lists[name] = ll
	}
	return ll
}

func loadLocalLists(dir string) (*routercommon.GeoSiteList, error) {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	lists := make(map[string]*localList)
	for _, dirEntry := range dirEntries {
		if dirEntry.IsDir() || strings.HasPrefix(dirEntry.Name(), ".") {
			continue
		}
		name := strings.ToLower(dirEntry.Name())
		if err := loadLocalList(lists, name, filepath.Join(dir, dirEntry.Name())); err != nil {
			return nil, err
		}
	}
	names := make([]string, 0, len(lists))
	for name := range lists {
		names = append(names, name)
	}
	sort.Strings(names)
	siteList := new(routercommon.GeoSiteList)
	for _, name := range names {
		entries, err := lists[name].resolve(name, lists)
		if err != nil {
			return nil, err
		}
		siteList.Entry = append(siteList.Entry, makeLocalSite(name, entries))
	}
	return siteList, nil
}

func loadLocalList(lists map[string]*localList, name string, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	ll := getOrCreateLocalList(lists, name)
	scanner := bufio.NewScanner(file)
	lineIdx := 0
	for scanner.Scan() {
		lineIdx++
		line, _, _ := strings.Cut(scanner.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		typ, rule, typeSpecified := strings.Cut(line, ":")
		if !typeSpecified {
			typ, rule = localRuleTypeDomain, typ
		} else {
			typ = strings.ToLower(typ)
		}
		switch typ {
		case localRuleTypeInclude:
			inc, err := parseLocalInclusion(rule)
			if err != nil {
				return fmt.Errorf("%s:%d: %w", path, lineIdx, err)
			}
			ll.inclusions = append(ll.inclusions, inc)
		case localRuleTypeDomain, localRuleTypeFull, localRuleTypeKeyword, localRuleTypeRegexp:
			entry, affs, err := parseLocalEntry(typ, rule)
			if err != nil {
				return fmt.Errorf("%s:%d: %w", path, lineIdx, err)
			}
			for _, aff := range affs {
				affList := getOrCreateLocalList(lists, strings.ToLower(aff))
				affList.entries = append(affList.entries, entry)
			}
			ll.entries = append(ll.entries, entry)
		default:
			return fmt.Errorf("%s:%d: unsupported rule type %q", path, lineIdx, typ)
		}
	}
	return scanner.Err()
}

func parseLocalEntry(typ string, rule string) (*localEntry, []string, error) {
	entry := &localEntry{typ: typ}
	parts := strings.Fields(rule)
	if len(parts) == 0 {
		return nil, nil, fmt.Errorf("empty domain rule")
	}
	entry.value = strings.ToLower(parts[0])
	if typ == localRuleTypeRegexp {
		if _, err := regexp.Compile(parts[0]); err != nil {
			return nil, nil, fmt.Errorf("invalid regexp %q: %w", parts[0], err)
		}
		entry.value = parts[0]
	}
	var affs []string
	for _, part := range parts[1:] {
		switch part[0] {
		case '@':
			attr := strings.ToLower(part[1:])
			if attr == "" {
				return nil, nil, fmt.Errorf("empty attribute in %q", rule)
			}
			entry.attrs = append(entry.attrs, attr)
		case '&':
			aff := strings.ToUpper(part[1:])
			if aff == "" {
				return nil, nil, fmt.Errorf("empty affiliation in %q", rule)
			}
			affs = append(affs, aff)
		default:
			return nil, nil, fmt.Errorf("unknown field %q", part)
		}
	}
	sort.Strings(entry.attrs)
	uniq := entry.attrs[:0]
	for _, attr := range entry.attrs {
		if len(uniq) == 0 || uniq[len(uniq)-1] != attr {
			uniq = append(uniq, attr)
		}
	}
	entry.attrs = uniq
	return entry, affs, nil
}

func parseLocalInclusion(rule string) (*localInclusion, error) {
	parts := strings.Fields(rule)
	if len(parts) == 0 {
		return nil, fmt.Errorf("empty inclusion")
	}
	inc := &localInclusion{source: strings.ToLower(parts[0])}
	for _, part := range parts[1:] {
		if part[0] != '@' {
			return nil, fmt.Errorf("unknown field %q in inclusion", part)
		}
		attr := strings.ToLower(part[1:])
		if banned, ok := strings.CutPrefix(attr, "-"); ok {
			inc.banAttrs = append(inc.banAttrs, banned)
		} else {
			inc.mustAttrs = append(inc.mustAttrs, attr)
		}
	}
	return inc, nil
}

// isMatchAttrFilters mirrors isMatchAttrFilters of upstream
// v2fly/domain-list-community.
func isMatchAttrFilters(entry *localEntry, inc *localInclusion) bool {
	if len(entry.attrs) == 0 {
		return len(inc.mustAttrs) == 0
	}
	for _, must := range inc.mustAttrs {
		found := false
		for _, attr := range entry.attrs {
			if attr == must {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, ban := range inc.banAttrs {
		for _, attr := range entry.attrs {
			if attr == ban {
				return false
			}
		}
	}
	return true
}

func (ll *localList) resolve(name string, lists map[string]*localList) ([]*localEntry, error) {
	if ll.resolved {
		return ll.final, nil
	}
	if ll.resolving {
		return nil, fmt.Errorf("circular include on list %q", name)
	}
	ll.resolving = true
	merged := make(map[string]*localEntry)
	for _, entry := range ll.entries {
		merged[entry.key()] = entry
	}
	for _, inc := range ll.inclusions {
		target, ok := lists[inc.source]
		if !ok {
			fmt.Fprintf(os.Stderr, "warning: include %q referenced by %q not found, skipped\n", inc.source, name)
			continue
		}
		included, err := target.resolve(inc.source, lists)
		if err != nil {
			return nil, err
		}
		for _, entry := range included {
			if isMatchAttrFilters(entry, inc) {
				merged[entry.key()] = entry
			}
		}
	}
	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	final := make([]*localEntry, 0, len(keys))
	for _, key := range keys {
		final = append(final, merged[key])
	}
	ll.final = final
	ll.resolved = true
	ll.resolving = false
	return final, nil
}

func makeLocalSite(name string, entries []*localEntry) *routercommon.GeoSite {
	site := &routercommon.GeoSite{
		CountryCode: name,
		Domain:      make([]*routercommon.Domain, 0, len(entries)),
	}
	for _, entry := range entries {
		domain := &routercommon.Domain{Value: entry.value}
		switch entry.typ {
		case localRuleTypeDomain:
			domain.Type = routercommon.Domain_RootDomain
		case localRuleTypeFull:
			domain.Type = routercommon.Domain_Full
		case localRuleTypeKeyword:
			domain.Type = routercommon.Domain_Plain
		case localRuleTypeRegexp:
			domain.Type = routercommon.Domain_Regex
		}
		for _, attr := range entry.attrs {
			domain.Attribute = append(domain.Attribute, &routercommon.Domain_Attribute{
				Key:        attr,
				TypedValue: &routercommon.Domain_Attribute_BoolValue{BoolValue: true},
			})
		}
		site.Domain = append(site.Domain, domain)
	}
	return site
}
