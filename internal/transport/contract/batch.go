package contract

import (
	"net/http"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// batchOperation is task.create_batch (P-05): 201 with each item filed.
func batchOperation() Operation {
	return Operation{Name: ops.OpTaskCreateBatch, args: batchMembers(), Result: BatchCreated(), Tool: BatchTool(), Status: http.StatusCreated}
}

// batchMembers are task.create_batch's arguments (04#6.1, 05#7.1): 1 to 50 items, each
// task.create's fields with local_name, parent and links, and the reason on every event. An item
// takes neither task.create's reason nor its inherit, so neither is offered on one.
func batchMembers() []member {
	item := TaskCreate()
	item.Description = "One task: task.create's fields, its local_name, and its parent and links, which may name another item as @name."
	for _, name := range []string{"reason", "inherit"} {
		delete(item.Properties, name)
		item.PropertyOrder = slices.DeleteFunc(item.PropertyOrder, func(n string) bool { return n == name })
	}
	item.Properties[domain.BatchLocalName] = described(str(), "The item's name in this call, which other items use as @name.")
	item.Properties[domain.BatchParent] = described(str(), "The parent: a task's id or key, or @name for another item.")
	item.Properties[domain.BatchLinks] = described(listOf(object("A link from this item's task.",
		req("kind", enumOf("link_kind")), req("to", described(str(), "A task's id or key, or @name for another item.")),
		opt("note", described(str(), "Why the link exists.")))), "Links from this item's task, made after every task is filed.")
	item.PropertyOrder = append([]string{domain.BatchLocalName, domain.BatchParent, domain.BatchLinks}, item.PropertyOrder...)
	item.Required = append([]string{domain.BatchLocalName}, item.Required...)
	items := listOf(item)
	items.MinItems, items.MaxItems = new(1), new(domain.BatchMax)
	return []member{req(domain.BatchItems, described(items, "The tasks to file, all or none.")), reason()}
}

func batchRow() *Schema {
	return object("One filed item.", req(domain.BatchLocalName, str()), req("id", id()), req("key", str()), req("status", enumOf("status")))
}

// BatchCreated is task.create_batch's REST answer: each item in input order.
func BatchCreated() *Schema {
	return object("The tasks filed, in input order.", req(domain.BatchItems, listOf(batchRow())))
}

// BatchTool is task_create_batch's result: each item's local name and TaskRef, in input order.
func BatchTool() *Schema {
	return object("The tasks filed, in input order.", req("created", listOf(object("One filed item.",
		req(domain.BatchLocalName, str()), req("task", TaskRef())))))
}
