plugins {
    alias(libs.plugins.kotlin.multiplatform)
    alias(libs.plugins.compose.multiplatform)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

kotlin {
    wasmJs { browser() }

    applyDefaultHierarchyTemplate()

    sourceSets {
        commonMain.dependencies {
            implementation(libs.androidx.navigationevent.compose)
            api(libs.compose.foundation)
            api(libs.compose.lifecycle.viewmodel)
            api(libs.compose.lifecycle.runtime)
            api(libs.compose.resources)
            api(libs.miuix.ui)
            api(libs.miuix.preference)
            api(libs.miuix.glass)
            api(libs.miuix.blur)
            api(libs.miuix.icons.symbol)
            api(libs.miuix.nav)
            api(libs.miuix.squircle)
            api(libs.kotlinx.serialization.json)
        }
        val skikoMain = create("skikoMain") { dependsOn(commonMain.get()) }
        wasmJsMain.get().dependsOn(skikoMain)
        commonTest.dependencies {
            implementation(kotlin("test"))
            implementation(libs.kotlinx.coroutines.test)
        }
    }
}

val copySharedArtwork = tasks.register<Sync>("copySharedArtwork") {
    from(layout.projectDirectory.file("artwork/drawable-nodpi/netproxy_icon_artwork.png")) {
        into("drawable")
    }
    into(layout.buildDirectory.dir("panelResources"))
}

compose.resources {
    packageOfResClass = "com.fanjv.netproxy.shared.resources"
    publicResClass = true
    customDirectory("skikoMain", layout.dir(copySharedArtwork.map { it.destinationDir }))
}
