module agent-nexus-core

go 1.23.0

require (
	agent-nexus-test-channels v0.0.0
	github.com/aws/aws-sdk-go-v2/config v1.31.21
	github.com/aws/aws-sdk-go-v2/credentials v1.18.25
	github.com/aws/aws-sdk-go-v2/service/s3 v1.95.1
	github.com/aws/smithy-go v1.24.0
	github.com/getkin/kin-openapi v0.133.0
	github.com/go-webauthn/webauthn v0.13.4
	github.com/golang-jwt/jwt/v5 v5.2.3
	github.com/google/uuid v1.6.0
	golang.org/x/sync v0.16.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/libc v1.66.3
	modernc.org/sqlite v1.38.2
)

require (
	github.com/aws/aws-sdk-go-v2 v1.41.1 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.7.4 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.18.13 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.4.17 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.7.17 // indirect
	github.com/aws/aws-sdk-go-v2/internal/ini v1.8.4 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.4.17 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.4 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.9.8 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.13.17 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.19.17 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.30.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.35.7 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.41.0 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/fxamacker/cbor/v2 v2.9.0 // indirect
	github.com/go-openapi/jsonpointer v0.21.0 // indirect
	github.com/go-openapi/swag v0.23.0 // indirect
	github.com/go-webauthn/x v0.1.23 // indirect
	github.com/google/go-tpm v0.9.5 // indirect
	github.com/josharian/intern v1.0.0 // indirect
	github.com/mailru/easyjson v0.7.7 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mitchellh/mapstructure v1.5.0 // indirect
	github.com/mohae/deepcopy v0.0.0-20170929034955-c48cc78d4826 // indirect
	github.com/ncruces/go-strftime v0.1.9 // indirect
	github.com/oasdiff/yaml v0.0.0-20250309154309-f31be36b4037 // indirect
	github.com/oasdiff/yaml3 v0.0.0-20250309153720-d2182401db90 // indirect
	github.com/perimeterx/marshmallow v1.1.5 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/woodsbury/decimal128 v1.3.0 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/yuin/goldmark v1.7.8 // indirect
	golang.org/x/crypto v0.40.0 // indirect
	golang.org/x/exp v0.0.0-20250620022241-b7579e27df2b // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.11.0 // indirect
)

replace agent-nexus-test-channels => ../tests/channels

require agent-nexus-visualreport v0.0.0

replace agent-nexus-visualreport => ../contracts/visualreport

require agent-nexus-contracts-go-client v0.0.0

replace agent-nexus-contracts-go-client => ../contracts/gen/go

require (
	agent-nexus-askrules v0.0.0
	agent-nexus-markdownhygiene v0.0.0
	agent-nexus-reviewlinks v0.0.0
	agent-nexus-safehttp v0.0.0
	filippo.io/age v1.2.1
	github.com/klauspost/compress v1.18.0
	golang.org/x/sys v0.34.0
)

replace agent-nexus-askrules => ../contracts/askrules

replace agent-nexus-markdownhygiene => ../contracts/markdownhygiene

replace agent-nexus-reviewlinks => ../contracts/reviewlinks

replace agent-nexus-safehttp => ../contracts/safehttp
