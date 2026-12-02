-- +goose Up
-- A predicted expense: an instalment of a card purchase still to come, created when a statement
-- shows an earlier one ("2/6"). prediction_key names the purchase (its description, purchase date
-- and number of instalments) and prediction_no the instalment. Predicted rows never count as
-- spending or in balances, whatever their date; they count only as a liability's upcoming debt
-- until an import matches them to the bank's line (or removes them).
ALTER TABLE transactions
    ADD COLUMN prediction_key text CHECK (char_length(prediction_key) <= 600),
    ADD COLUMN prediction_no  smallint CHECK (prediction_no > 0),
    ADD CONSTRAINT transactions_prediction_check CHECK ((prediction_key IS NULL) = (prediction_no IS NULL));
CREATE INDEX transactions_prediction_idx ON transactions (wallet_id, prediction_key) WHERE prediction_key IS NOT NULL;

-- +goose Down
DROP INDEX transactions_prediction_idx;
ALTER TABLE transactions
    DROP CONSTRAINT transactions_prediction_check,
    DROP COLUMN prediction_no,
    DROP COLUMN prediction_key;
