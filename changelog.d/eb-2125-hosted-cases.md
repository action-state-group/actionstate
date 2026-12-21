- The hosted ARD deploy gains a `cases` service (evidencebook#2125): the public Evidence Request endpoint for ASG's demo
  report pages. It runs `capsulectl book serve` behind a front that limits each client to 120 requests an hour and every
  client together to 1 GiB of replies a UTC day. The day's allowance is kept in the bucket, so a restart does not reset
  it, and each reply is charged before it is sent. `server.py seed-cases` makes the demo book inside GCP. The deploy and
  an hourly probe check one verified fetch (`examples/ard/hosted/DEPLOY.md` 10). The sellers' per-address limiter now
  holds at most 50,000 addresses and drops expired ones without a scan.
