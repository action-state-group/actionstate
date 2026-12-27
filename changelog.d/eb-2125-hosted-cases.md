- The hosted `cases` endpoint (`examples/ard/hosted`) asks Cloud Run to turn it off after about 100,000 requests in a UTC
  day, refused ones included, and then stays off until its operator turns it on: Cloud Run bills every request that
  reaches the container (evidencebook#2482).
