module github.com/action-state-group/actionstate/report/viewer/go/receipt/internal/gen

go 1.27.5

replace github.com/action-state-group/actionstate/report/viewer/go => ../../..

require (
	github.com/action-state-group/actionstate/report/viewer/go v0.0.0-00010101000000-000000000000
	github.com/evanw/esbuild v0.28.2
)

require golang.org/x/sys v0.0.0-20220715151400-c0bba94af5f8 // indirect
