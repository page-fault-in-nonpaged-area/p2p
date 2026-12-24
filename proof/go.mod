module github.com/page-fault-in-nonpaged-area/p2p/proof

go 1.26.0

require (
	github.com/aws/aws-sdk-go-v2 v1.51.2
	github.com/aws/aws-sdk-go-v2/credentials v1.22.3
	github.com/aws/aws-sdk-go-v2/service/s3 v1.119.3
	github.com/jackc/pgx/v5 v5.13.0
	github.com/johannesboyne/gofakes3 v1.4.0
	github.com/page-fault-in-nonpaged-area/p2p-d v0.0.0
	github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard v0.0.0
	go.yaml.in/yaml/v4 v4.0.0
)

require (
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.2 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.32 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.11.21 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.21.2 // indirect
	github.com/aws/smithy-go v1.32.0 // indirect
	github.com/go-json-experiment/json v1.27.2 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/ryszard/goskiplist v0.0.0-20150312221310-2dfbae5fcf46 // indirect
	go.shabbyrobe.org/gocovmerge v0.0.0-20230507111327-fa4f82cfbf4d // indirect
	golang.org/x/text v0.41.0 // indirect
	golang.org/x/tools v0.48.0 // indirect
)

replace github.com/page-fault-in-nonpaged-area/p2p-d => ../../p2p-d

replace github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard => ../../p2p-d/pkg/guard
