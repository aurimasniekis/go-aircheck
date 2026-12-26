package app

import (
	"context"
	"log/slog"
	"path/filepath"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/media"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/provider/coverart"
	"github.com/aurimasniekis/go-aircheck/internal/provider/musicbrainz"
	"github.com/aurimasniekis/go-aircheck/internal/provider/pwr"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tmdb"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tv24"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tvdb"
	"github.com/aurimasniekis/go-aircheck/internal/radio"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/watch"
)

// product makes Aircheck's own services. The modules of modules.go offer
// them.
func (a *App) product() {
	a.Sources = sources.New(a.Store, a.log, providerTypes())
	a.Channels = channels.New(a.Store, a.Sources, a.log)
	a.Radio = radio.New(a.Store, a.Sources, a.Channels, a.log)
	a.Guide = guide.New(a.Store, a.Sources, a.Channels, a.log)
	a.Media = media.New(a.Store, a.Sources, a.Channels, filepath.Join(a.cfg.Data.Dir, "artwork"), a.log)
	a.Sources.Changed = func() {
		a.Radio.Wake()
		a.Guide.Wake()
		a.Media.Reset()
	}
	a.Guide.OnListing = a.Media.Listing
	a.Watch = watch.New(a.Store, a.Channels, a.Guide, a.Radio, a.log)
	a.Guide.OnAiring = func(ctx context.Context, tx *sqlitedb.Tx, id int64, _ bool) error {
		if err := a.Media.Airing(ctx, tx, id); err != nil {
			return err
		}
		return a.Watch.Airing(ctx, tx, id)
	}
	a.Radio.OnTrack, a.Radio.OnPlayback = a.Media.Track, a.Watch.Playback
	a.Media.OnMedia = a.Watch.Airings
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
		{ //nolint:gosec // addresses of where to get a key, not a key
			ID: "tmdb", Family: sources.Metadata, Name: "TMDB",
			Description: "Films, series, people, posters and ratings, in many languages.",
			Website:     "https://www.themoviedb.org", Attribution: "This product uses the TMDB API but is not endorsed or certified by TMDB.",
			DefaultEndpoint: tmdb.DefaultEndpoint, Secret: "required", SecretHelp: "The API read access token or the API key of your own account: https://www.themoviedb.org/settings/api",
			Capabilities: (&tmdb.Client{}).Capabilities(), Regions: []provider.Region{},
			Open: func(c provider.Config, _ *slog.Logger) (provider.Provider, error) { return tmdb.New(c) },
		},
		{ //nolint:gosec // see above
			ID: "tvdb", Family: sources.Metadata, Name: "TheTVDB",
			Description: "Series, seasons, episodes and films. Strong in anime. It has no ratings.",
			Website:     "https://thetvdb.com", Attribution: "Metadata provided by TheTVDB. Please consider adding missing information or subscribing.",
			DefaultEndpoint: tvdb.DefaultEndpoint, Secret: "required", SecretHelp: "The API key of your own project, or key:PIN when it needs a subscriber's PIN: https://thetvdb.com/api-information",
			Capabilities: (&tvdb.Client{}).Capabilities(), Regions: []provider.Region{},
			Open: func(c provider.Config, _ *slog.Logger) (provider.Provider, error) { return tvdb.New(c) },
		},
		{
			ID: "musicbrainz", Family: sources.Metadata, Name: "MusicBrainz",
			Description: "Artists, recordings and albums. One request a second, so a long history takes a while.",
			Website:     "https://musicbrainz.org", Attribution: "Music metadata: MusicBrainz",
			DefaultEndpoint: musicbrainz.DefaultEndpoint, Secret: "none",
			Capabilities: (&musicbrainz.Client{}).Capabilities(), Regions: []provider.Region{},
			Open: func(c provider.Config, _ *slog.Logger) (provider.Provider, error) { return musicbrainz.New(c) },
		},
		{
			ID: "cover_art_archive", Family: sources.Metadata, Name: "Cover Art Archive",
			Description: "Covers of the albums MusicBrainz knows.",
			Website:     "https://coverartarchive.org", Attribution: "Covers: Cover Art Archive",
			DefaultEndpoint: coverart.DefaultEndpoint, Secret: "none",
			Capabilities: (&coverart.Client{}).Capabilities(), Regions: []provider.Region{},
			Open: func(c provider.Config, _ *slog.Logger) (provider.Provider, error) { return coverart.New(c) },
		},
	}
}
