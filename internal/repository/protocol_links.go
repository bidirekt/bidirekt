package repository

import (
	"context"
)

// ProtocolLinks asks every registered protocol for its links.
type ProtocolLinks struct {
	databases Databases
	links     []Links
}

func NewProtocolLinks(databases Databases, links []Links) *ProtocolLinks {
	return &ProtocolLinks{databases: databases, links: links}
}

func (this *ProtocolLinks) ParticipantLinks(ctx context.Context, participantID int64) []Link {
	var links []Link
	for _, protocol := range this.links {
		links = append(links, protocol.ParticipantLinks(ctx, PoolOf(ctx, this.databases), participantID)...)
	}

	return links
}

func (this *ProtocolLinks) CounterpartURL(ctx context.Context, name string) (string, bool) {
	url, found := this.CounterpartURLs(ctx, []string{name})[name]

	return url, found
}

func (this *ProtocolLinks) CounterpartURLs(ctx context.Context, names []string) map[string]string {
	urls := map[string]string{}
	if len(names) == 0 {
		return urls
	}

	for _, protocol := range this.links {
		for name, url := range protocol.CounterpartURLs(ctx, PoolOf(ctx, this.databases), names) {
			if _, found := urls[name]; !found {
				urls[name] = url
			}
		}
	}

	return urls
}
