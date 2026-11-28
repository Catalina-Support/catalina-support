package services

import (
	"strconv"
)

// encargo is what is requested from the engine: the job it does and what is actually sent to it.
type task struct {
	system string
	user   string
	text   string
}

// taskOf builds the task for one of the two fields.
//
// **They are two different tasks, and that is why they are two requests** (docs/modules/ai.md,
// decision 7): "what the ticket is about" and "what happened last" are not summarized the same way,
// and a single text for both would come out worse for both.
//
// The split is this, and it is measured against the real engine (llama.cpp with
// Qwen2.5-1.5B-Instruct, 2026-09-27):
//
//   - the **system message** states the job: what the ticket is about, or what happened last;
//   - the **user message** carries the ticket text and, **at the end**, the format requirement: the
//     exact JSON object with its two keys and nothing else, with the template in front of the
//     model's eyes. It goes at the end on purpose, because it is the last thing the model reads
//     before writing and it is what sticks most to a small model;
//   - and the request body carries `response_format: {"type": "json_object"}`, the other half of
//     what makes the JSON come out clean.
//
// The ticket text is trimmed from the beginning (decision 6).
func taskOf(kind Kind, text string, palabras int, language string) task {
	content := trimJerarquizado(text)
	return task{
		system: oficioOf(kind, language),
		user:   content + "\n\n" + exigenciaOfFormat(kind, palabras, language),
		text:   content,
	}
}

// oficioOf is what is requested from each field, which is the only thing that changes between the
// two tasks.
func oficioOf(kind Kind, language string) string {
	if language == "en" {
		switch kind {
		case SummaryKind:
			return "You summarize help desk tickets. State WHAT THE TICKET IS ABOUT in one direct present-tense sentence: what is happening to the requester and what they need. For a main ticket, focus on its subject and TARGET_REASON description. For an internal ticket, summarize its subject and TARGET_REASON escalation reason. Ignore later actions and the linked ticket's activity."
		case LastAction:
			return "You summarize help desk tickets. State WHAT HAPPENED LAST in one direct past-tense sentence. The mandatory fact is identified by TARGET_LAST_EVENT, TARGET_LAST_ACTOR, TARGET_LAST_STATE and TARGET_LAST_COMMENT. Preserve the actor name and action; use the linked comment only to explain why. The linked ticket is context, never the target."
		}
	}
	switch kind {
	case SummaryKind:
		return "Eres quien resume tickets en una mesa de ayuda. Escribe DE QUÉ VA EL TICKET en una sola " +
			"frase, en presente y sin rodeos, como se lo contarías a un compañero que va a atenderlo: " +
			"qué le pasa a quien lo abrió y qué necesita. Para un ticket principal, usa su asunto y la " +
			"descripción TARGET_REASON. Para un ticket interno, resume su asunto y el motivo de escalado " +
			"TARGET_REASON. Ignora las acciones posteriores y la actividad del ticket enlazado."
	case LastAction:
		return "Eres quien resume tickets en una mesa de ayuda. Escribe QUÉ FUE LO ÚLTIMO QUE PASÓ en " +
			"este ticket, en una sola frase, en pasado y sin rodeos. El hecho obligatorio está separado " +
			"como TARGET_LAST_EVENT, TARGET_LAST_ACTOR, TARGET_LAST_STATE y TARGET_LAST_COMMENT. Conserva " +
			"el nombre del actor y la acción; usa el comentario vinculado sólo para explicar el porqué. " +
			"El ticket enlazado aporta contexto, pero nunca sustituye al objetivo."
	}

	return ""
}

// exigenciaOfFormat is the module contract, and it goes in the user message: **a JSON object with
// the two texts and no other field** (docs/modules/ai.md, decision 3), with English written at the
// same time as Spanish and not translated afterwards (section 7).
//
// The template is shown as is —`{"es": "…", "en": "…"}`— because that is what makes the model answer
// that object and not its own: it was measured that without it the keys are invented, and with it
// the answer comes out fine even for a 6,000-character ticket.
func exigenciaOfFormat(kind Kind, palabras int, language string) string {
	if language == "en" {
		ejemplo := "A meaningful summary sentence."
		if kind == LastAction {
			ejemplo = "The requester opened the ticket and described the reported problem."
		}
		return "Do not invent anything absent from the ticket. Preserve every proper name exactly as written. Use at most " + strconv.Itoa(palabras) +
			` words. Return exactly {"text":"` + ejemplo + `"}; replace the example sentence with the summary and never return placeholders such as ..., — or N/A.`
	}
	ejemplo := "Una frase de resumen con contenido."
	if kind == LastAction {
		ejemplo = "El usuario abrió el ticket y describió el problema reportado."
	}
	return "No inventes nada que no esté en el ticket y conserva cada nombre propio exactamente como está escrito. " +
		"No pases de " + strconv.Itoa(palabras) + " palabras. " +
		`Devuelve exactamente {"text":"` + ejemplo + `"}; sustituye la frase de ejemplo por el resumen y nunca devuelvas marcadores como ..., — o N/A.`
}

func reforzarTask(task task, language string) task {
	refuerzo := "Your previous answer was invalid. Answer with a complete sentence containing letters and meaningful ticket information. Never answer with only punctuation, ..., — or N/A."
	if language == "es" {
		refuerzo = "Tu respuesta anterior no fue válida. Contesta con una frase completa que tenga letras e información real del ticket. Nunca respondas sólo con puntuación, ..., — o N/A."
	}
	task.user += "\n\n" + refuerzo
	return task
}
