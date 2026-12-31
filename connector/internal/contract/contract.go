// Capability preconditions must be cheap and free of side effects ("" = holds).
// An adapter that does not implement a capability's interface does not have that capability.
package contract

// CONTRACT: the version of the contract, carried by every declaration to
// Odea (`agora_contrat.CONTRAT`).
const CONTRACT = 1

const MaxReason = 200

const MaxText = 200

// Bound of the model catalogue declared per tool: the server's dl.MODELES_MAX. cursor-agent declares 256 of them, as measured.
const MaxModels = 300

// Length of a model label, the server's dl.LIBELLE_MODELE_MAX: 48 characters at cursor-agent, "(NO ZDR)" included.
const MaxModelLabel = 60

const (
	Observed = "observed"
	Assumed  = "assumed"
)
