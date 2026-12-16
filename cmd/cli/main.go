// Command cli prints current balance/consumptions state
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

	client := lidlconnect.NewClient(&lidlconnect.Account{
		Username: envutil.MustStr("LIDL_CONNECT_USERNAME"),
		Password: envutil.MustStr("LIDL_CONNECT_PASSWORD"),
		Name:     "default",
	}, envutil.StrDef("LIDL_CONNECT_HOST", lidlconnect.DefaultAPIHost))

	balance, err := client.GetBalanceInfo()
	if err != nil {
		log.Fatal().Err(err).Msg("get balance")
	}
	log.Info().Interface("balance", balance).Send()

	tariff, err := client.GetBookedTariff()
	if err != nil {
		log.Fatal().Err(err).Msg("get tariff")
	}
	log.Info().Interface("tariff", tariff).Send()

	consumptions, err := client.GetConsumptions()
	if err != nil {
		log.Fatal().Err(err).Msg("get consumptions")
	}
	log.Info().Interface("consumptions", consumptions).Send()
}
