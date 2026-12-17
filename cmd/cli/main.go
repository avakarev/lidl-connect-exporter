// Command cli fetches balance, booked tariff and consumptions once and logs the API responses.
// It is a developer tool and is not shipped in the image.
package main

import (
	"github.com/avakarev/go-util/buildmeta"
	"github.com/avakarev/go-util/envutil"
	"github.com/avakarev/go-util/zerologutil"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func main() {
	zerologutil.MustInit()
	log.Info().Interface("buildmeta", buildmeta.New()).Send()

	if err := run(); err != nil {
		log.Fatal().Err(err).Send()
	}
}

// run queries each data source in turn and stops at the first error.
// Client errors already name the failing query.
func run() error {
	client := lidlconnect.NewClient(&lidlconnect.Account{
		Username: envutil.MustStr("LIDL_CONNECT_USERNAME"),
		Password: envutil.MustStr("LIDL_CONNECT_PASSWORD"),
		Name:     "default",
	}, envutil.StrDef("LIDL_CONNECT_HOST", lidlconnect.DefaultAPIHost))

	balance, err := client.GetBalanceInfo()
	if err != nil {
		return err
	}
	log.Info().Interface("balance", balance).Send()

	tariff, err := client.GetBookedTariff()
	if err != nil {
		return err
	}
	log.Info().Interface("tariff", tariff).Send()

	consumptions, err := client.GetConsumptions()
	if err != nil {
		return err
	}
	log.Info().Interface("consumptions", consumptions).Send()
	return nil
}
