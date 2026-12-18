package orders

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestMissingDatabaseDoesNotCreateFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	result, err := List(context.Background(), path)
	if err != nil || result.DatabaseExists || len(result.Orders) != 0 {
		t.Fatalf("unexpected result %#v %v", result, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created missing database")
	}
}

func TestListPreservesCurrentCycleAndExcludesArchivedOrders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.sqlite")
	database, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Exec(`PRAGMA journal_mode=WAL;
 CREATE TABLE application_metadata(key TEXT,value TEXT);
 INSERT INTO application_metadata VALUES('orders_cycle','2');
 CREATE TABLE production_orders(number INTEGER, id TEXT, public_number INTEGER,number_cycle INTEGER,body TEXT,state TEXT,created_at INTEGER,archived_at INTEGER);
 INSERT INTO production_orders VALUES(1,'old',1,1,'{"name":"Old","products":[]}', 'prepared',123,NULL),
 (2,'archived',1,2,'{"name":"Archived","products":[]}', 'prepared',124,125),
 (3,'current',2,2,'{"name":"Current","products":[{}]}', 'prepared',126,NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := List(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if !result.DatabaseExists || len(result.Orders) != 1 {
		t.Fatalf("unexpected snapshot %#v", result)
	}
	order := result.Orders[0]
	if order.ID != "current" || order.Number != 2 || order.Cycle != 2 || order.Products != 1 {
		t.Fatalf("unexpected order %#v", order)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM production_orders").Scan(&count); err != nil || count != 3 {
		t.Fatal("existing orders changed")
	}
}

func TestIncompatibleDatabaseFailsWithoutMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	database, _ := sql.Open("sqlite", path)
	if _, err := database.Exec("CREATE TABLE preserved(value TEXT)"); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := List(context.Background(), path); err == nil {
		t.Fatal("accepted incompatible database")
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='production_orders'").Scan(&count); err != nil || count != 0 {
		t.Fatal("schema changed")
	}
}

func TestWindowsDriveIsNotTreatedAsSQLiteAuthority(t *testing.T) {
	if sqlitePath("C:/Users/user name/app.sqlite") != "/C:/Users/user name/app.sqlite" {
		t.Fatal("Windows drive became a URI authority")
	}
}
