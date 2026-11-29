-- Write the forward SQL migration here.
CREATE TABLE daily_prices (
    entity_id  INT           NOT NULL REFERENCES entities(id),
    trade_date DATE          NOT NULL,
    open       NUMERIC(18,4) NOT NULL,
    high       NUMERIC(18,4) NOT NULL,
    low        NUMERIC(18,4) NOT NULL,
    close      NUMERIC(18,4) NOT NULL,
    adj_close  NUMERIC(18,4),
    volume     BIGINT        NOT NULL,
    PRIMARY KEY (entity_id, trade_date)
);