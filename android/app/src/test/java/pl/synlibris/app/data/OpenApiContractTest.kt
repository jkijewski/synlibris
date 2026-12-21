package pl.synlibris.app.data

import kotlinx.serialization.KSerializer
import kotlinx.serialization.descriptors.SerialDescriptor
import org.junit.Assert.assertTrue
import org.junit.Test
import org.yaml.snakeyaml.Yaml
import java.io.File

/**
 * NFR-120: the app's models are written by hand, so this test reads the API
 * contract (api/openapi.yaml, which the server is tested against) and fails
 * when the app expects a field the NAS does not describe. Fields the app
 * ignores are fine.
 */
class OpenApiContractTest {
    @Suppress("UNCHECKED_CAST")
    private val schemas: Map<String, Map<String, Any?>> by lazy {
        val f = generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "api/openapi.yaml") }.first { it.exists() }
        val doc = Yaml().load<Map<String, Any?>>(f.readText())
        (doc["components"] as Map<String, Any?>)["schemas"] as Map<String, Map<String, Any?>>
    }

    /** Property names of a schema, following allOf and $ref. */
    @Suppress("UNCHECKED_CAST")
    private fun properties(schema: Map<String, Any?>): Set<String> {
        val out = mutableSetOf<String>()
        (schema["properties"] as? Map<String, Any?>)?.let { out += it.keys }
        (schema["\$ref"] as? String)?.let { out += properties(schemas.getValue(it.substringAfterLast('/'))) }
        (schema["allOf"] as? List<Map<String, Any?>>)?.forEach { out += properties(it) }
        return out
    }

    private val pairs: List<Pair<KSerializer<*>, String>> = listOf(
        VersionInfo.serializer() to "Version",
        User.serializer() to "User",
        Counts.serializer() to "Counts",
        Summary.serializer() to "Summary",
        Item.serializer() to "Item",
        ItemInput.serializer() to "ItemInput",
        Copy.serializer() to "Copy",
        Contributor.serializer() to "Contributor",
        Identifier.serializer() to "Identifier",
        FieldSource.serializer() to "FieldSource",
        Marks.serializer() to "Marks",
        Location.serializer() to "Location",
        Series.serializer() to "Series",
        SeriesVolume.serializer() to "SeriesVolume",
        Loan.serializer() to "Loan",
        LoanNotice.serializer() to "LoanNotice",
        Friend.serializer() to "Friend",
        Wish.serializer() to "Wish",
        ShareOptions.serializer() to "ShareOptions",
        ShareInfo.serializer() to "Share",
        Record.serializer() to "LookupResult.candidate", // a merged record: Record plus where each field came from
        LookupResult.serializer() to "LookupResult",
        Ownership.serializer() to "Ownership",
        ApiErrorBody.serializer() to "Error",
    )

    private fun names(d: SerialDescriptor) = (0 until d.elementsCount).map { d.getElementName(it) }

    @Test fun appModelsUseOnlyDescribedFields() {
        val problems = pairs.flatMap { (ser, schema) ->
            val known = schema.split('.').let { p ->
                val top = schemas[p[0]] ?: error("no schema ${p[0]} in openapi.yaml")
                @Suppress("UNCHECKED_CAST")
                properties(if (p.size == 1) top else (top["properties"] as Map<String, Map<String, Any?>>).getValue(p[1]))
            }
            names(ser.descriptor).filter { it !in known }.map { "${ser.descriptor.serialName.substringAfterLast('.')}.$it is not in schema $schema" }
        }
        assertTrue(problems.joinToString("\n"), problems.isEmpty())
    }
}
