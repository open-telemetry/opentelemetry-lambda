module github.com/open-telemetry/opentelemetry-lambda/collector

go 1.26.10

toolchain go1.26.12

replace github.com/open-telemetry/opentelemetry-lambda/collector/confmap/converter/disablequeuedretryconverter => ./confmap/converter/disablequeuedretryconverter

replace github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension => ./extension/awslambdaextension

replace github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension => ./extension/encoding/awslambdalogsencodingextension

replace github.com/open-telemetry/opentelemetry-lambda/collector/lambdacomponents => ./lambdacomponents

replace github.com/open-telemetry/opentelemetry-lambda/collector/processor/coldstartprocessor => ./processor/coldstartprocessor

replace github.com/open-telemetry/opentelemetry-lambda/collector/processor/decoupleprocessor => ./processor/decoupleprocessor

replace github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver => ./receiver/telemetryapireceiver

// fixes ambiguous import error: found package cloud.google.com/go/compute/metadata in multiple modules:
//        cloud.google.com/go
//        cloud.google.com/go/compute
// Force cloud.google.com/go to be at least v0.107.0, so that the metadata is not present.
replace cloud.google.com/go => cloud.google.com/go v0.123.0

require (
	github.com/open-telemetry/opentelemetry-collector-contrib/confmap/provider/s3provider v0.167.0
	github.com/open-telemetry/opentelemetry-collector-contrib/confmap/provider/secretsmanagerprovider v0.167.0
	github.com/open-telemetry/opentelemetry-lambda/collector/confmap/converter/disablequeuedretryconverter v0.0.0-00010101000000-000000000000
	github.com/open-telemetry/opentelemetry-lambda/collector/extension/awslambdaextension v0.0.0-00010101000000-000000000000
	github.com/open-telemetry/opentelemetry-lambda/collector/lambdacomponents v0.98.0
	github.com/stretchr/testify v1.12.1
	go.opentelemetry.io/collector/component v1.73.0
	go.opentelemetry.io/collector/confmap v1.73.0
	go.opentelemetry.io/collector/confmap/provider/envprovider v1.73.0
	go.opentelemetry.io/collector/confmap/provider/fileprovider v1.73.0
	go.opentelemetry.io/collector/confmap/provider/httpprovider v1.73.0
	go.opentelemetry.io/collector/confmap/provider/httpsprovider v1.73.0
	go.opentelemetry.io/collector/confmap/provider/yamlprovider v1.73.0
	go.opentelemetry.io/collector/exporter/exportertest v0.167.0
	go.opentelemetry.io/collector/otelcol v0.167.0
	go.opentelemetry.io/collector/receiver/receivertest v0.167.0
	go.opentelemetry.io/collector/service v0.167.0
	go.uber.org/zap v1.28.0
)

require (
	cloud.google.com/go/auth v0.24.8 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.3.1 // indirect
	cloud.google.com/go/compute/metadata v0.10.0 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/azcore v1.24.1 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/azidentity v1.15.0 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/internal v1.13.1 // indirect
	github.com/AzureAD/microsoft-authentication-library-for-go v1.10.1 // indirect
	github.com/GehirnInc/crypt v0.0.0-20230320061759-8cc1b52080c5 // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/Showmax/go-fqdn v1.0.0 // indirect
	github.com/alecthomas/participle/v2 v2.1.4 // indirect
	github.com/alecthomas/units v0.0.0-20240927000941-0f3dac36c52b // indirect
	github.com/antchfx/xmlquery v1.6.0 // indirect
	github.com/antchfx/xpath v1.4.1 // indirect
	github.com/aws/aws-sdk-go-v2 v1.51.1 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.1 // indirect
	github.com/aws/aws-sdk-go-v2/config v1.34.2 // indirect
	github.com/aws/aws-sdk-go-v2/credentials v1.22.2 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.20.16 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.19 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.19 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.19 // indirect
	github.com/aws/aws-sdk-go-v2/service/ec2 v1.356.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/ecs v1.109.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.31 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.11.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.19 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.21.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/s3 v1.119.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/secretsmanager v1.53.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/signin v1.16.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.41.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.46.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.57.2 // indirect
	github.com/aws/smithy-go v1.31.2 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/brunoscheufler/aws-ecs-metadata-go v0.0.0-20221221133751-67e37ae746cd // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cenkalti/backoff/v7 v7.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/errdefs v1.0.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/dennwc/varint v1.0.0 // indirect
	github.com/digitalocean/go-metadata v0.0.0-20250129100319-e3650a3df44b // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/go-connections v0.8.2 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/elastic/go-grok v0.3.1 // indirect
	github.com/elastic/lunes v0.2.2 // indirect
	github.com/emicklei/go-restful/v3 v3.14.0 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/foxboron/go-tpm-keyfiles v0.0.0-20260902202739-8c9c2d1005f4 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/fxamacker/cbor/v2 v2.10.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/go-openapi/core/json v0.0.5 // indirect
	github.com/go-openapi/go-yaml v0.0.6 // indirect
	github.com/go-openapi/jsonpointer v1.0.4 // indirect
	github.com/go-openapi/jsonreference v1.0.4 // indirect
	github.com/go-openapi/swag v0.30.1 // indirect
	github.com/go-openapi/swag/cmdutils v0.30.1 // indirect
	github.com/go-openapi/swag/conv v0.30.1 // indirect
	github.com/go-openapi/swag/fileutils v0.30.1 // indirect
	github.com/go-openapi/swag/jsonutils v0.30.1 // indirect
	github.com/go-openapi/swag/loading v0.30.1 // indirect
	github.com/go-openapi/swag/mangling v0.30.1 // indirect
	github.com/go-openapi/swag/netutils v0.30.1 // indirect
	github.com/go-openapi/swag/pools v0.30.1 // indirect
	github.com/go-openapi/swag/stringutils v0.30.1 // indirect
	github.com/go-openapi/swag/typeutils v0.30.1 // indirect
	github.com/go-openapi/swag/yamlutils v0.30.1 // indirect
	github.com/go-resty/resty/v2 v2.17.2 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/gobwas/glob v1.1.0 // indirect
	github.com/goccy/go-json v0.12.0 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang-collections/go-datastructures v0.0.0-20150211160725-59788d5eb259 // indirect
	github.com/golang-jwt/jwt/v5 v5.4.0 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/google/gnostic-models v0.7.3 // indirect
	github.com/google/go-tpm v0.9.9-0.20261030171821-c395998989d7 // indirect
	github.com/google/s2a-go v0.1.11 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.26 // indirect
	github.com/googleapis/gax-go/v2 v2.27.1 // indirect
	github.com/grafana/regexp v0.0.0-20261125153703-2a302228d4e4 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.34.0 // indirect
	github.com/hashicorp/consul/api v1.35.1 // indirect
	github.com/hashicorp/errwrap v1.1.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-hclog v1.6.3 // indirect
	github.com/hashicorp/go-immutable-radix v1.3.1 // indirect
	github.com/hashicorp/go-metrics v0.7.0 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/hashicorp/go-rootcerts v1.1.0 // indirect
	github.com/hashicorp/go-version v1.9.0 // indirect
	github.com/hashicorp/golang-lru v1.0.2 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/hashicorp/serf v0.11.0 // indirect
	github.com/hetznercloud/hcloud-go/v2 v2.54.0 // indirect
	github.com/iancoleman/strcase v0.3.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jonboulle/clockwork v0.5.0 // indirect
	github.com/jpillora/backoff v1.1.0 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/knadh/koanf/maps v0.1.3 // indirect
	github.com/knadh/koanf/providers/confmap v1.0.1 // indirect
	github.com/knadh/koanf/v2 v2.4.1 // indirect
	github.com/kylelemons/godebug v1.1.0 // indirect
	github.com/lightstep/go-expohisto v1.0.0 // indirect
	github.com/linode/go-metadata v0.4.0 // indirect
	github.com/lufia/plan9stats v0.0.0-20261101121723-be84dd9509a0 // indirect
	github.com/magefile/mage v1.17.2 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mdlayher/socket v0.8.0 // indirect
	github.com/mdlayher/vsock v1.4.0 // indirect
	github.com/mitchellh/copystructure v1.2.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/reflectwalk v1.0.2 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/moby/moby/api v1.57.1 // indirect
	github.com/moby/moby/client v0.6.4 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.3-0.20250322232337-35a7c28c31ee // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/mwitkow/go-conntrack v0.0.0-20190716064945-2f068394615f // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/connector/spanmetricsconnector v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/exporter/prometheusremotewriteexporter v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/basicauthextension v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/encoding/jsonlogencodingextension v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/internal/basicauth v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/internal/credentialsfile v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/internal/secretprovider v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/extension/sigv4authextension v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/aws/ecsutil v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/common v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/coreinternal v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/filter v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/k8sconfig v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/metadataproviders v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/internal/pdatautil v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/expohisto v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/ottl v1.6.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/ottl/contexts/xprofile v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/ottl/xottl v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/pdatautil v0.161.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/resourcetotelemetry v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/sampling v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/translator/prometheus v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/pkg/translator/prometheusremotewrite v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/processor/filterprocessor v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/processor/probabilisticsamplerprocessor v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/processor/resourcedetectionprocessor v0.167.0 // indirect
	github.com/open-telemetry/opentelemetry-collector-contrib/processor/transformprocessor v1.6.0 // indirect
	github.com/open-telemetry/opentelemetry-lambda/collector/extension/encoding/awslambdalogsencodingextension v0.0.0-00010101000000-000000000000 // indirect
	github.com/open-telemetry/opentelemetry-lambda/collector/processor/coldstartprocessor v0.98.0 // indirect
	github.com/open-telemetry/opentelemetry-lambda/collector/processor/decoupleprocessor v0.0.0-00010101000000-000000000000 // indirect
	github.com/open-telemetry/opentelemetry-lambda/collector/receiver/telemetryapireceiver v0.98.0 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/openshift/api v0.0.0-20261215204011-22fdc63c3a3e // indirect
	github.com/openshift/client-go v0.0.0-20261214180137-7b67c2ff1549 // indirect
	github.com/pandatix/go-abnf v0.5.5 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/pkg/browser v0.0.0-20240102092130-5ac0b6a4141c // indirect
	github.com/pmezard/go-difflib v1.0.1-0.20181226105442-5d4384ee4fb2 // indirect
	github.com/power-devops/perfstat v0.0.0-20260916203055-22a1a467d9f0 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_golang/exp v0.0.0-20261215114515-bcecaf535044 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.74.0 // indirect
	github.com/prometheus/otlptranslator v1.0.0 // indirect
	github.com/prometheus/procfs v0.23.0 // indirect
	github.com/prometheus/prometheus v0.317.0 // indirect
	github.com/prometheus/sigv4 v0.5.0 // indirect
	github.com/rs/cors v1.11.1 // indirect
	github.com/shirou/gopsutil/v4 v4.26.11 // indirect
	github.com/spf13/cobra v1.10.2 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/stretchr/objx v0.9.0 // indirect
	github.com/tg123/go-htpasswd v1.2.5 // indirect
	github.com/tidwall/gjson v1.21.3 // indirect
	github.com/tidwall/match v1.2.0 // indirect
	github.com/tidwall/pretty v1.3.1 // indirect
	github.com/tidwall/tinylru v1.2.1 // indirect
	github.com/tidwall/wal v1.2.1 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/twmb/murmur3 v1.2.2 // indirect
	github.com/ua-parser/uap-go v0.0.0-20261216081616-4178930606d8 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	github.com/zeebo/xxh3 v1.2.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/collector/client v1.73.0 // indirect
	go.opentelemetry.io/collector/component/componentstatus v0.167.0 // indirect
	go.opentelemetry.io/collector/component/componenttest v0.167.0 // indirect
	go.opentelemetry.io/collector/config/configauth v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configcompression v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configgrpc v1.73.0 // indirect
	go.opentelemetry.io/collector/config/confighttp v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configmiddleware v1.73.0 // indirect
	go.opentelemetry.io/collector/config/confignet v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configopaque v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configoptional v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configretry v1.73.0 // indirect
	go.opentelemetry.io/collector/config/configstorage v0.167.0 // indirect
	go.opentelemetry.io/collector/config/configtelemetry v0.167.0 // indirect
	go.opentelemetry.io/collector/config/configtls v1.73.0 // indirect
	go.opentelemetry.io/collector/confmap/xconfmap v0.167.0 // indirect
	go.opentelemetry.io/collector/connector v0.167.0 // indirect
	go.opentelemetry.io/collector/connector/connectortest v0.167.0 // indirect
	go.opentelemetry.io/collector/connector/xconnector v0.167.0 // indirect
	go.opentelemetry.io/collector/consumer v1.73.0 // indirect
	go.opentelemetry.io/collector/consumer/consumererror v0.167.0 // indirect
	go.opentelemetry.io/collector/consumer/consumererror/xconsumererror v0.167.0 // indirect
	go.opentelemetry.io/collector/consumer/consumertest v0.167.0 // indirect
	go.opentelemetry.io/collector/consumer/xconsumer v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter v1.73.0 // indirect
	go.opentelemetry.io/collector/exporter/debugexporter v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter/exporterhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter/exporterhelper/xexporterhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter/otlpexporter v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter/otlphttpexporter v0.167.0 // indirect
	go.opentelemetry.io/collector/exporter/xexporter v0.167.0 // indirect
	go.opentelemetry.io/collector/extension v1.73.0 // indirect
	go.opentelemetry.io/collector/extension/extensionauth v1.73.0 // indirect
	go.opentelemetry.io/collector/extension/extensioncapabilities v0.167.0 // indirect
	go.opentelemetry.io/collector/extension/extensionmiddleware v0.167.0 // indirect
	go.opentelemetry.io/collector/extension/extensiontest v0.167.0 // indirect
	go.opentelemetry.io/collector/extension/xextension v0.167.0 // indirect
	go.opentelemetry.io/collector/featuregate v1.73.0 // indirect
	go.opentelemetry.io/collector/internal/componentalias v0.167.0 // indirect
	go.opentelemetry.io/collector/internal/fanoutconsumer v0.167.0 // indirect
	go.opentelemetry.io/collector/internal/memorylimiter v0.167.0 // indirect
	go.opentelemetry.io/collector/internal/sharedcomponent v0.167.0 // indirect
	go.opentelemetry.io/collector/internal/statusutil v0.167.0 // indirect
	go.opentelemetry.io/collector/internal/telemetry v0.167.0 // indirect
	go.opentelemetry.io/collector/pdata v1.73.0 // indirect
	go.opentelemetry.io/collector/pdata/pprofile v0.167.0 // indirect
	go.opentelemetry.io/collector/pdata/testdata v0.167.0 // indirect
	go.opentelemetry.io/collector/pdata/xpdata v0.167.0 // indirect
	go.opentelemetry.io/collector/pipeline v1.73.0 // indirect
	go.opentelemetry.io/collector/pipeline/xpipeline v0.167.0 // indirect
	go.opentelemetry.io/collector/processor v1.73.0 // indirect
	go.opentelemetry.io/collector/processor/batchprocessor v0.167.0 // indirect
	go.opentelemetry.io/collector/processor/memorylimiterprocessor v0.167.0 // indirect
	go.opentelemetry.io/collector/processor/processorhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/processor/processorhelper/xprocessorhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/processor/processortest v0.167.0 // indirect
	go.opentelemetry.io/collector/processor/xprocessor v0.167.0 // indirect
	go.opentelemetry.io/collector/receiver v1.73.0 // indirect
	go.opentelemetry.io/collector/receiver/otlpreceiver v1.73.0 // indirect
	go.opentelemetry.io/collector/receiver/receiverhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/receiver/receiverhelper/xreceiverhelper v0.167.0 // indirect
	go.opentelemetry.io/collector/receiver/xreceiver v0.167.0 // indirect
	go.opentelemetry.io/collector/service/hostcapabilities v0.167.0 // indirect
	go.opentelemetry.io/contrib/bridges/otelzap v0.21.1 // indirect
	go.opentelemetry.io/contrib/detectors/akamai v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/alibaba/ecs v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/aws/ec2/v2 v2.7.0 // indirect
	go.opentelemetry.io/contrib/detectors/aws/ecs v1.48.0 // indirect
	go.opentelemetry.io/contrib/detectors/aws/eks v1.48.0 // indirect
	go.opentelemetry.io/contrib/detectors/aws/elasticbeanstalk v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/aws/lambda v0.73.0 // indirect
	go.opentelemetry.io/contrib/detectors/azure/azureaks v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/azure/azureappservice v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/azure/azurecontainerapps v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/azure/azurefunctions v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/azure/azurevm v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/consul v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/digitalocean v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/docker v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/dynatrace v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/gcp v1.48.0 // indirect
	go.opentelemetry.io/contrib/detectors/heroku v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/hetzner v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/ibmcloud/classic v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/ibmcloud/vpc v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/k8sapi v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/kubeadm v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/openshift v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/openstack/nova v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/scaleway v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/tencent/cvm v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/upcloud v0.20.0 // indirect
	go.opentelemetry.io/contrib/detectors/vultr v0.20.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.73.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.73.0 // indirect
	go.opentelemetry.io/contrib/otelconf v0.28.0 // indirect
	go.opentelemetry.io/contrib/propagators/autoprop v0.73.0 // indirect
	go.opentelemetry.io/contrib/propagators/aws v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/b3 v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/jaeger v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/ot v1.48.0 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc v0.24.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp v0.24.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/prometheus v0.70.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdoutlog v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdoutmetric v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdouttrace v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.12.0 // indirect
	go.opentelemetry.io/proto/slim/otlp v1.12.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/exp v0.0.0-20261221221335-b60be12c2001 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	gonum.org/v1/gonum v0.17.0 // indirect
	google.golang.org/api v0.319.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261221170044-6871568f69e5 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261221170044-6871568f69e5 // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/evanphx/json-patch.v4 v4.13.0 // indirect
	gopkg.in/inf.v0 v0.9.1 // indirect
	k8s.io/api v0.37.4 // indirect
	k8s.io/apimachinery v0.37.4 // indirect
	k8s.io/client-go v0.37.4 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	k8s.io/kube-openapi v0.0.0-20260821135717-be32def86098 // indirect
	k8s.io/utils v0.0.0-20261209134722-0fdc4ec4e9cd // indirect
	sigs.k8s.io/json v0.0.0-20260909141634-11ed52e25bc5 // indirect
	sigs.k8s.io/randfill v1.0.0 // indirect
	sigs.k8s.io/structured-merge-diff/v6 v6.4.2 // indirect
	sigs.k8s.io/yaml v1.6.0 // indirect
)
