// Command status checks the current status of every configured account: it fetches balance,
// booked tariff and consumptions live from the LIDL Connect API once and prints the results.
// It exits non-zero if any account fails. It is a developer tool and is not shipped in the image.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/avakarev/go-util/buildmeta"
	"github.com/avakarev/go-util/zerologutil"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/config"
	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func main() {
	zerologutil.MustInit()
	log.Info().Interface("buildmeta", buildmeta.New()).Send()

	if err := run(); err != nil {
		log.Fatal().Err(err).Send()
	}
}

// run queries each account in turn, until SIGINT/SIGTERM cancels the requests.
// A failing account doesn't stop the others: their errors are joined and returned once every account has been queried.
func run() error {
	clients, err := config.Clients(os.Environ())
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var errs []error
	for _, client := range clients {
		if err := dump(ctx, client); err != nil {
			errs = append(errs, fmt.Errorf("account %q: %w", client.AccountName(), err))
		}
	}
	return errors.Join(errs...)
}

// dump queries each data source of the client's account in turn and stops at the first error.
// Client errors already name the failing query.
func dump(ctx context.Context, client *lidlconnect.Client) error {
	logger := log.With().Str("account", client.AccountName()).Logger()

	balance, err := client.GetBalanceInfo(ctx)
	if err != nil {
		return err
	}
	logger.Info().Interface("balance", balance).Send()

	tariff, err := client.GetBookedTariff(ctx)
	if err != nil {
		return err
	}
	logger.Info().Interface("tariff", tariff).Send()

	consumptions, err := client.GetConsumptions(ctx)
	if err != nil {
		return err
	}
	logger.Info().Interface("consumptions", consumptions).Send()
	return nil
}
