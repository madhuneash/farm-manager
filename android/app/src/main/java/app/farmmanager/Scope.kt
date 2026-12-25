package app.farmmanager

import org.json.JSONObject

// What belongs to which animal. Anything opened from one animal, flock, kind of animal, plot or hive offers only its own
// medicines, feed, places and money; from the home page, where no kind is known (null), it offers everything.

internal fun isFish(species: String?) = species != null && species !in mammals && species !in poultry && species != "bees"

/** A medicine or feed kept for one kind of animal is only for that kind; one with no kind is for all of them. */
internal fun fits(item: JSONObject, species: String?) = species == null || item.s("species_id").let { it.isEmpty() || it == species }

private val waters = setOf("pond", "tank", "aquarium", "hatchery")

/** Whether this kind of animal can be kept in a place of this kind. */
internal fun livesIn(species: String?, place: String): Boolean = when {
    species == null -> true
    isFish(species) -> place in waters || place == "cage"
    place == "store" -> false
    place == "incubator" -> species in poultry
    place in waters -> species == "duck"
    else -> true
}

/** What a medicine can spoil for a while: a cow gives no eggs, and a hen no milk. */
internal fun waitsFor(species: String?): List<String> = listOfNotNull(
    "milk".takeIf { species == null || species in dairy },
    "meat".takeIf { species !in setOf("dog", "horse") },
    "eggs".takeIf { species == null || species in poultry },
)

/** The money categories that make sense for what the + was pressed on. */
internal fun moneyCategories(kind: String, c: QuickContext): List<String> {
    val all = when (kind) { "income" -> incomeCategories; "setup" -> setupCategories; else -> expenseCategories }
    val sp = c.species
    val male = c.subjectType == "animal" && !c.female
    val own: Set<String> = when {
        c.bees || c.subjectType == "hive" -> when (kind) {
            "income" -> setOf("honey", "beeswax")
            "setup" -> setOf("beehives", "equipment", "vehicle")
            else -> setOf("feed", "medicine", "labour", "transport", "repairs")
        }
        c.crops || c.subjectType == "plot" -> when (kind) {
            "income" -> setOf("crop_sale", "fodder_sale", "subsidy")
            "setup" -> setOf("land_preparation", "irrigation", "nursery", "equipment", "utilities", "fencing", "vehicle")
            else -> setOf("seeds", "fertilizer", "labour", "water", "electricity", "transport", "repairs")
        }
        c.subjectType == "location" -> when (kind) {
            "income" -> emptySet()
            "setup" -> setOf(if (isFish(sp)) "ponds_tanks" else "housing", "equipment", "utilities", "fencing")
            else -> setOf("repairs", "bedding", "electricity", "water", "labour", "transport")
        }
        c.plants || c.subjectType == "houseplant" -> when (kind) {
            "income" -> setOf("plant_sale")
            "setup" -> setOf("nursery", "irrigation", "equipment")
            else -> setOf("fertilizer", "seeds", "water", "labour", "transport")
        }
        sp == null -> return all
        kind == "setup" -> setOf(if (isFish(sp)) "ponds_tanks" else "housing", "equipment", "utilities", "livestock_purchase", "fencing", "vehicle")
        kind != "income" -> setOf("feed", "medicine", "vet", "labour", "electricity", "water", "transport", "repairs") + (if (isFish(sp)) emptySet() else setOf("bedding"))
        isFish(sp) -> setOf("fish_sale", "subsidy")
        sp in poultry -> setOf("bird_sale", "meat_sale", "manure", "subsidy") + (if (male) emptySet() else setOf("eggs"))
        else -> setOf("animal_sale", "manure", "breeding_fee", "subsidy") + (if (sp in dairy && !male) setOf("milk") else emptySet()) + (if (sp in setOf("dog", "horse")) emptySet() else setOf("meat_sale"))
    }
    return all.filter { it in own || it == "other" }
}

/** Whether an urgent task belongs in the strip above this page: on a record's own page only its own, elsewhere all of them. */
internal fun concerns(page: Page?, task: JSONObject): Boolean = when (page) {
    is Page.Animal -> page.id
    is Page.Batch -> page.id
    is Page.Plant -> page.id
    is Page.Plot -> page.id
    is Page.Hive -> page.id
    is Page.Store -> page.id
    is Page.FeedItem -> page.id
    is Page.Place -> page.id
    is Page.Places -> page.species?.let { "" }
    is Page.Planner -> ""
    is Page.Breeding -> ""
    is Page.Improve -> if (page.what == Improve.NextCrop) page.arg else ""
    is Page.Vaccines -> page.subject?.substringAfter('|') ?: page.species?.let { "" }
    is Page.PastTrees -> page.plot.ifEmpty { null }
    is Page.Help -> page.id.takeIf { page.type.isNotEmpty() }
    else -> null
}?.let { it == task.s("subject_id") && it.isNotEmpty() } ?: true

/**
 * The vaccines for one kind of animal ([species] null: every kind). With a [subject] ("animal|id" or "batch|id"), its own
 * schedule: the farm's vaccines for its kind and sex, with what was changed for it in their place and what only it gets at the end.
 */
internal fun vaccineList(plan: JSONObject, species: String?, subject: String? = null): List<JSONObject> {
    val sex = subject?.let { k -> plan.optJSONArray("subjects").list { getJSONObject(it) }.firstOrNull { "${it.s("subject_type")}|${it.s("subject_id")}" == k }?.s("sex") }.orEmpty()
    val farms = plan.optJSONArray("vaccines").list { getJSONObject(it) }
        .filter { v -> (species == null || species in v.optJSONArray("species").list { getString(it) }) && (sex.isEmpty() || v.s("sex").isEmpty() || v.s("sex") == sex) }
    val own = subject?.let { plan.optJSONObject("own")?.optJSONArray(it) }.list { getJSONObject(it) }.associateBy { it.s("id") }
    val ids = farms.map { it.s("id") }.toSet()
    return farms.map { own[it.s("id")] ?: it } + own.values.filter { it.s("id") !in ids }
}
