package app

import (
	"log/slog"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/provider/pwr"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tv24"
	"github.com/aurimasniekis/go-aircheck/internal/radio"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
)

// product makes Aircheck's own services. The modules of modules.go offer
// them.
func (a *App) product() {
	a.Sources = sources.New(a.Store, a.log, providerTypes())
	a.Channels = channels.New(a.Store, a.Sources, a.log)
	a.Radio = radio.New(a.Store, a.Sources, a.Channels, a.log)
	a.Guide = guide.New(a.Store, a.Sources, a.Channels, a.log)
	a.Sources.Changed = func() {
		a.Radio.Wake()
		a.Guide.Wake()
	}
}

// providerTypes are the providers of this version. A new one is a package
// under internal/provider and an entry here.
func providerTypes() []sources.Type {
	return []sources.Type{
		{
			ID: "power_hit_radio", Family: sources.Broadcast, Name: "Power Hit Radio",
			Description: "What the Lithuanian station plays now, with its shows and presenters.",
			Website:     "https://powerhitradio.tv3.lt", Attribution: "Playlist data: Power Hit Radio",
			DefaultEndpoint: pwr.DefaultEndpoint, DefaultInterval: int(pwr.Interval.Seconds()), Secret: "none",
			Capabilities: []provider.Capability{provider.ChannelDiscovery, provider.CurrentTrack, provider.CurrentProgram, provider.Presenters}, Regions: []provider.Region{},
			Open: func(c provider.Config, _ *slog.Logger) (provider.Provider, error) { return pwr.New(c) },
		},
		{
			ID: "tv24", Family: sources.Broadcast, Name: "TV24",
			Description: "Television schedules of ten European markets, from the MCP server of TV24.",
			Website:     tv24.Attribution, Attribution: "TV schedules: " + tv24.Attribution,
			DefaultEndpoint: tv24.DefaultEndpoint, Secret: "optional",
			SecretHelp:   "Without a key only today's schedule is available, and 60 calls an hour. Get one at https://tv.ee/my, Account.",
			Capabilities: []provider.Capability{provider.RegionDiscovery, provider.ChannelDiscovery, provider.CurrentProgram, provider.ProgramSchedule, provider.HistoricalDays, provider.ProgramDetails},
			Regions:      tv24.Regions(),
			Open:         func(c provider.Config, log *slog.Logger) (provider.Provider, error) { return tv24.New(c, log) },
		},
	}
}
