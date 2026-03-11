# Documentation

This document is just a draft for the later, real documentation.


## Logging

- Output is written to stdout
- Log messages and informative, user-facing messages are written to stderr
- If there is no output, user-facing messages and log SHOULD STILL BE WRITTEN TO STDERR
- tty-aware output: 
    - tty -> interactive rendering mode
    - non-tty -> plain text mode (static, non-interactive)


## Concurrency

The common flag `--parallel` allows to control concurrency. Most ofently,
this controls the number of concurrent entities being processed. This is
directly propotional to the number of concurrent HTTP requests, but not
necessarily equal to it.

As a general rule, higher `--parallel` values will speed up any I/O operation.
Nonetheless, there may be some hard caps limiting the maximum number of
concurrent HTTP requests.

It's although a good idea (for long running tasks) to keep `--parallel` at a
reasonable (low) value to avoid unnecessary resource contention and to be nice
to the server 