package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"crawler/control-plane/internal/store"
	"github.com/google/uuid"
)

type Input struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	JSONSchema  json.RawMessage `json:"jsonSchema"`
}

var ErrInUse = errors.New("数据集已被任务或历史执行引用，仅可修改名称、描述和字段显示名。调整结构请复制为新数据集")
var fieldName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)

func ValidName(s string) bool { return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 200 }

func Save(ctx context.Context, q *store.Queries, id uuid.UUID, in Input) (store.Dataset, error) {
	var result store.Dataset
	if !ValidName(in.Name) || strings.TrimSpace(in.Description) == "" {
		return result, store.Invalid("数据集名称或描述无效")
	}
	schema, err := ParseSchema(in.JSONSchema)
	if err != nil {
		return result, err
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return result, err
	}
	if id == uuid.Nil {
		id, err = uuid.NewV7()
		if err != nil {
			return result, err
		}
		return q.CreateDataset(ctx, store.CreateDatasetParams{ID: id, Name: in.Name, Description: in.Description, JsonSchema: raw})
	}
	err = q.WithDatasetLock(ctx, id, func(tx *store.Queries) error {
		used, err := tx.DatasetInUse(ctx, id)
		if err != nil {
			return err
		}
		if used {
			old, err := tx.GetDataset(ctx, id)
			if err != nil {
				return err
			}
			previous, err := ParseSchema(old.JsonSchema)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(previous.Definition(true), schema.Definition(true)) {
				return ErrInUse
			}
		}
		result, err = tx.UpdateDataset(ctx, store.UpdateDatasetParams{
			ID: id, Name: in.Name, Description: in.Description, JsonSchema: raw,
		})
		return err
	})
	return result, err
}

func Delete(ctx context.Context, q *store.Queries, id uuid.UUID) error {
	return q.WithDatasetLock(ctx, id, func(tx *store.Queries) error {
		used, err := tx.DatasetInUse(ctx, id)
		if err != nil {
			return err
		}
		if used {
			return ErrInUse
		}
		return tx.DeleteDataset(ctx, id)
	})
}
