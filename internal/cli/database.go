package cli

import (
	"context"
	"sort"
	"strings"

	glesys "github.com/glesys/glesys-go/v8"
	"github.com/spf13/cobra"
)

func (a *app) databaseCommands() *cobra.Command {
	root := &cobra.Command{Use: "database", Aliases: []string{"dbaas"}, Short: "Manage database instances (DBaaS), their databases and users"}
	root.AddCommand(command("list", "List database instances ordered by ID", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.connect(c); err != nil {
			return err
		}
		v, err := a.client.Databases.List(a.ctx)
		if err != nil {
			return err
		}
		rows := nonNil(*v)
		sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
		return a.result(rows)
	}))
	root.AddCommand(command("plans", "List instance plans", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.connect(c); err != nil {
			return err
		}
		v, err := a.client.Databases.ListPlans(a.ctx)
		if err != nil {
			return err
		}
		rows := []planOut{}
		for _, p := range *v {
			rows = append(rows, newPlanOut(p))
		}
		return a.result(rows)
	}))
	root.AddCommand(command("engines", "List engines and the versions that can be created", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.connect(c); err != nil {
			return err
		}
		v, err := a.client.Databases.ListEngines(a.ctx)
		if err != nil {
			return err
		}
		return a.result(nonNil(*v))
	}))
	root.AddCommand(command("get ID", "Get an instance with its databases and users", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if err := a.connect(c); err != nil {
			return err
		}
		v, err := a.client.Databases.Details(a.ctx, args[0])
		if err != nil {
			return err
		}
		return a.databaseResult(v)
	}))

	var secretFile string
	conn := command("connection ID", "Get the admin connection string (contains the password)", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if err := a.connect(c); err != nil {
			return err
		}
		d, err := a.secretDestination(c, secretFile)
		if err != nil {
			return err
		}
		if d != nil {
			defer d.Close()
		}
		v, err := a.client.Databases.ConnectionString(a.ctx, args[0])
		if err != nil {
			return err
		}
		if err = deliver(d, v.ConnectionString); err != nil {
			return err
		}
		return a.result(map[string]any{"id": args[0], "connectionstring": v.ConnectionString})
	})
	conn.Flags().StringVar(&secretFile, "secret-output-file", "", "New file for the connection string (exact bytes; no newline added)")

	var plan, instance string
	cost := command("cost", "Estimate the cost of a plan, for a new or existing instance", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if instance != "" {
			if err := validateID(instance); err != nil {
				return err
			}
		}
		if strings.TrimSpace(plan) == "" {
			return invalid("plan must not be empty")
		}
		if err := a.connect(c); err != nil {
			return err
		}
		v, err := a.client.Databases.EstimatedCost(a.ctx, glesys.EstimatedCostParams{ID: instance, PlanKey: plan})
		if err != nil {
			return err
		}
		return a.result(v)
	})
	cost.Flags().StringVar(&plan, "plan", "", "Plan key from elg database plans")
	cost.Flags().StringVar(&instance, "instance", "", "Existing instance ID, to see the price difference")
	_ = cost.MarkFlagRequired("plan")

	root.AddCommand(conn, cost, a.databaseCreate())

	var allow []string
	allowlist := command("allowlist ID", "Replace the IP addresses allowed to connect", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		p := glesys.UpdateAllowlistParams{ID: args[0], AllowList: nonNil(allow)}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("allowlist", args[0], p)
		}
		v, err := a.client.Databases.UpdateAllowlist(a.ctx, p)
		if err != nil {
			return mutationError(err)
		}
		return a.databaseResult(v)
	})
	allowlist.Flags().StringSliceVar(&allow, "allow", nil, "Allowed IP address or CIDR; repeat or comma-separate; --allow= clears")
	_ = allowlist.MarkFlagRequired("allow")
	root.AddCommand(allowlist)

	root.AddCommand(a.databaseDelete("delete ID", "Delete an instance and all its data", "permanently destroy the instance, its databases and users",
		(*glesys.DatabaseService).Delete))

	db := &cobra.Command{Use: "db", Short: "Manage databases inside an instance"}
	var dbName string
	dbCreate := command("create INSTANCE_ID", "Create a database in an instance", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if strings.TrimSpace(dbName) == "" {
			return invalid("name must not be empty")
		}
		p := glesys.CreateInstanceDatabaseParams{InstanceID: args[0], Name: dbName}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("create", args[0], p)
		}
		v, err := a.client.Databases.CreateDatabase(a.ctx, p)
		if err != nil {
			return mutationError(err)
		}
		return a.databaseResult(v)
	})
	dbCreate.Flags().StringVar(&dbName, "name", "", "Database name")
	_ = dbCreate.MarkFlagRequired("name")
	db.AddCommand(dbCreate, a.databaseDelete("delete DATABASE_ID", "Delete a database in an instance", "permanently destroy the database and its data",
		(*glesys.DatabaseService).DeleteDatabase))

	user := &cobra.Command{Use: "user", Short: "Manage database users"}
	user.AddCommand(a.databaseUserCreate(), a.databaseUserPermissions(), a.databaseUserReset(),
		a.databaseDelete("delete USER_ID", "Delete a database user", "delete the user; clients using it lose access",
			(*glesys.DatabaseService).DeleteUser))
	root.AddCommand(db, user)
	return root
}

func (a *app) databaseDelete(use, short, consequence string, call func(*glesys.DatabaseService, context.Context, string) error) *cobra.Command {
	verb := strings.Fields(use)[0]
	return command(use, short+" after confirmation", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan(verb, args[0], nil)
		}
		if err := a.confirm(c, args[0], consequence); err != nil {
			return err
		}
		if err := call(a.client.Databases, a.ctx, args[0]); err != nil {
			return mutationError(err)
		}
		return a.operation(verb, args[0])
	})
}

func (a *app) databaseCreate() *cobra.Command {
	p := glesys.CreateDatabaseParams{}
	c := command("create", "Create a database instance", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		for _, s := range []string{p.Name, p.Engine, p.EngineVersion, p.PlanKey, p.DataCenterKey} {
			if strings.TrimSpace(s) == "" {
				return invalid("name, engine, engine-version, plan and datacenter must not be empty")
			}
		}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("create", p.Name, p)
		}
		v, err := a.client.Databases.Create(a.ctx, p)
		if err != nil {
			return mutationError(err)
		}
		return a.databaseResult(v)
	})
	f := c.Flags()
	f.StringVar(&p.Name, "name", "", "Instance name")
	f.StringVar(&p.Engine, "engine", "", "Engine from elg database engines, e.g. mysql")
	f.StringVar(&p.EngineVersion, "engine-version", "", "Engine version from elg database engines")
	f.StringVar(&p.PlanKey, "plan", "", "Plan key from elg database plans")
	f.StringVar(&p.DataCenterKey, "datacenter", "", "Datacenter key, e.g. dc-fbg1")
	f.StringSliceVar(&p.AllowList, "allow", nil, "Allowed IP address or CIDR; repeat or comma-separate")
	for _, n := range []string{"name", "engine", "engine-version", "plan", "datacenter"} {
		_ = c.MarkFlagRequired(n)
	}
	return c
}

func (a *app) databaseUserCreate() *cobra.Command {
	var name, secretFile string
	c := command("create INSTANCE_ID", "Create a user; the API returns its password", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if strings.TrimSpace(name) == "" {
			return invalid("name must not be empty")
		}
		p := glesys.CreateDatabaseUserParams{InstanceID: args[0], Name: name}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("create", args[0], p)
		}
		d, err := a.secretDestination(c, secretFile)
		if err != nil {
			return err
		}
		if d != nil {
			defer d.Close()
		}
		u, _, err := a.client.Databases.CreateUser(a.ctx, p)
		if err != nil {
			return mutationError(err)
		}
		if err = deliver(d, u.Password); err != nil {
			return err
		}
		return a.result(u)
	})
	c.Flags().StringVar(&name, "name", "", "User name")
	c.Flags().StringVar(&secretFile, "secret-output-file", "", "New file for the password (exact bytes; no newline added)")
	_ = c.MarkFlagRequired("name")
	return c
}

func (a *app) databaseUserReset() *cobra.Command {
	var secretFile string
	c := command("reset-password USER_ID", "Generate a new password after confirmation", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("reset-password", args[0], nil)
		}
		if err := a.confirm(c, args[0], "invalidate the existing password"); err != nil {
			return err
		}
		d, err := a.secretDestination(c, secretFile)
		if err != nil {
			return err
		}
		if d != nil {
			defer d.Close()
		}
		u, err := a.client.Databases.ResetUserPassword(a.ctx, args[0])
		if err != nil {
			return mutationError(err)
		}
		if err = deliver(d, u.Password); err != nil {
			return err
		}
		return a.result(u)
	})
	c.Flags().StringVar(&secretFile, "secret-output-file", "", "New file for the password (exact bytes; no newline added)")
	return c
}

func (a *app) databaseUserPermissions() *cobra.Command {
	var grants []string
	c := command("permissions USER_ID", "Replace a user's permissions", cobra.ExactArgs(1), func(c *cobra.Command, args []string) error {
		if err := validateID(args[0]); err != nil {
			return err
		}
		p := glesys.UpdateDatabaseUserPermissionParams{UserID: args[0], Permissions: []glesys.DatabaseUserPermission{}}
		for _, g := range grants {
			id, perm, ok := strings.Cut(g, "=")
			if !ok || validateID(id) != nil || !idPattern.MatchString(perm) {
				return invalid("grant must be DATABASE_ID=PERMISSION, e.g. db1=READ")
			}
			p.Permissions = append(p.Permissions, glesys.DatabaseUserPermission{DatabaseID: id, Permission: strings.ToUpper(perm)})
		}
		if err := a.connect(c); err != nil {
			return err
		}
		if a.dryRun {
			return a.plan("permissions", args[0], p)
		}
		v, err := a.client.Databases.SetUserPermissions(a.ctx, p)
		if err != nil {
			return mutationError(err)
		}
		return a.databaseResult(v)
	})
	c.Flags().StringSliceVar(&grants, "grant", nil, "DATABASE_ID=PERMISSION (READ or WRITE); repeat for several; --grant= removes all")
	_ = c.MarkFlagRequired("grant")
	return c
}

// planOut names the plan key plankey: output redacts any field named "key".
type planOut struct {
	PlanKey      string `json:"plankey"`
	CPUCores     int    `json:"cpucores"`
	MemoryInGib  int    `json:"memoryingib"`
	StorageInGib int    `json:"storageingib"`
}

func newPlanOut(p glesys.DatabasePlan) planOut {
	return planOut{p.Key, p.CPUCores, p.MemoryInGib, p.StorageInGib}
}

type databaseOut struct {
	*glesys.DatabaseDetails
	Plan planOut `json:"plan"`
}

func (a *app) databaseResult(v *glesys.DatabaseDetails) error {
	return a.result(databaseOut{v, newPlanOut(v.Plan)})
}
