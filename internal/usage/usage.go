package usage

import (
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"context"
	"database/sql"
	"time"
)

type Attempt struct {
	Backend  config.Backend
	Result   provider.Result
	Duration time.Duration
}

func (a Attempt) Cost() *float64 {
	u, p := a.Result.Usage, a.Backend.Price
	if u == nil || p == nil || p.Version == "" || a.Backend.Local || a.Backend.Mock {
		return nil
	}
	usd := (float64(u.Input)*p.Input + float64(u.Output)*p.Output) / 1e6
	return &usd
}

type Record struct {
	Key      int64
	Alias    string
	Status   int
	Start    time.Time
	Attempts []Attempt
}

func (r Record) Save(ctx context.Context, db *sql.DB) error {
	elapsed := time.Since(r.Start)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO requests(key_id,alias,status,latency_ms) VALUES($1,$2,$3,$4) RETURNING id`, r.Key, r.Alias, r.Status, elapsed.Milliseconds()).Scan(&id)
	if err != nil {
		return err
	}
	for i, a := range r.Attempts {
		b := a.Backend
		kind := "hosted"
		if b.Local {
			kind = "local"
		} else if b.Mock {
			kind = "mock"
		}
		var input, output, version any
		if u := a.Result.Usage; u != nil {
			input = u.Input
			output = u.Output
		}
		if b.Price != nil {
			version = b.Price.Version
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO provider_attempts(request_id,ordinal,provider,model,kind,status,latency_ms,incomplete,input_tokens,output_tokens,price_version,estimated_usd)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, i+1, b.Name, b.Model, kind, a.Result.Status, a.Duration.Milliseconds(), a.Result.Incomplete, input, output, version, a.Cost())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
func Summary(ctx context.Context, db *sql.DB, key int64) ([]byte, error) {
	var data []byte
	err := db.QueryRowContext(ctx, `SELECT json_build_object('requests',(SELECT count(*) FROM requests WHERE key_id=$1),
 'providers',COALESCE(json_agg(t),'[]'::json)) FROM (
 SELECT provider,model,kind,count(*) AS attempts,count(*) FILTER(WHERE incomplete) AS incomplete,
 sum(input_tokens) AS input_tokens,sum(output_tokens) AS output_tokens,
 count(*) FILTER (WHERE input_tokens IS NULL) AS unknown_usage,
 count(*) FILTER (WHERE kind='hosted' AND estimated_usd IS NULL) AS unknown_cost,
 sum(estimated_usd) AS estimated_usd
 FROM provider_attempts a JOIN requests r ON r.id=a.request_id WHERE r.key_id=$1 GROUP BY provider,model,kind ORDER BY provider
 ) t`, key).Scan(&data)
	return data, err
}
