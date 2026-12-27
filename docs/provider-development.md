# Provider development

A provider is a package below `internal/provider` and an entry in
`internal/app/product.go`. The rest of AirCheck does not know its name.

## A radio station

Implement these interfaces of `internal/provider`:

```go
type Provider interface {
	Capabilities() []Capability
	Validate(ctx context.Context) error // cheap; fails when the settings do not work
}

type ChannelLister interface {
	Channels(ctx context.Context, regions []string) ([]Channel, error)
}

type TrackSource interface {
	CurrentTrack(ctx context.Context, channelID string, at time.Time) (Track, error)
}
```

`Track.UID` is the station's own number for this playing of the track. Leave it
empty when there is none: playbacks are then inferred. Leave `StartAt` nil when
the station does not say it.

## A television service

Implement `ScheduleSource` in place of `TrackSource`. `Zone` says where a day of
the source begins, `Window` how many days it has, `BatchSize` how many channels
fit into a request. Add `DetailSource` when the source has entries of films.

## A metadata service

Implement `VideoSource`, `MusicSource` or `CoverSource` of `internal/metadata`.
Give every ID its namespace.

## Rules

- **Say only what the source says.** An empty field is right; a guess is not.
- Use `provider.NewClient`. It limits the size of answers, refuses private
  addresses and names AirCheck.
- Return the errors of the package: `ErrUnauthorized`, `ErrRateLimited` with its
  wait, `ErrNotFound`, `ErrInvalid`. They decide the state people see and when it
  is tried again.
- Keep to the limits of the service inside the provider.
- Treat all text as untrusted: cut it, never run it or put it into HTML.
- Do not log answers that can have personal data in them.
- Test with a local server and made-up answers in the real shape. No key and no
  copy of a real schedule goes into the repository.

Then add it to `providerTypes`, with its attribution, and write a page here.
`internal/provider/pwr` is the shortest example.
