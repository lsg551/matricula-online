# Performance Optimization

NOTE: first complete all features! – then optimize for performance

- [ ] use `io.CopyBuffer` instead of `io.Copy` to avoid allocating another buffer inside `io.Copy`
      research better: sometimes `io.Copy` skips this and uses optimized kernel-level paths
- [ ] if applicable, use `sync.Pool` to re-use allocated buffers
- [ ] maybe use a goroutine for writing to disk instead of looping over
      the channel
- [ ] use configurable concurrency everywhere, e.g. when sending requests to the server
      find a good balance (that is still configurable); e.g., it shouldn't be more than
      the own bandwidth

read https://goperf.dev/01-common-patterns/buffered-io/

Rate limit requests to the server: If an applications downloads a lot of files
in parallel via goroutines, more data may be requested than the own bandwidth
allows to receive, putting unnecessary strain on the server and potentially
leading to timeouts. How can this be mitigated?

- probably just limit concurrent downloads with a parameter
- https://pkg.go.dev/golang.org/x/time/rate
- https://pkg.go.dev/github.com/juju/ratelimit


Linux has a file handle limit of 1024 by default. The application should not
have more than 50-100 open files.
