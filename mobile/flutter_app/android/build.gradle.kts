allprojects {
    repositories {
        maven { url = uri("https://maven.aliyun.com/repository/google") }
        maven { url = uri("https://maven.aliyun.com/repository/public") }
        google()
        mavenCentral()
    }
}

val newBuildDir: Directory =
    rootProject.layout.buildDirectory
        .dir("../../build")
        .get()
rootProject.layout.buildDirectory.value(newBuildDir)

subprojects {
    val newSubprojectBuildDir: Directory = newBuildDir.dir(project.name)
    project.layout.buildDirectory.value(newSubprojectBuildDir)
}
subprojects {
    project.evaluationDependsOn(":app")
}

// Force every Android (sub)project to use the NDK we actually have installed.
// package:jni (pulled in transitively by shared_preferences_android) sets
// `android.ndkVersion = flutter.ndkVersion`, and FlutterExtension.ndkVersion is a
// read-only val defaulting to 28.2.13676358. That conflicts with our ndk.dir
// (27.0.12077973) and triggers AGP error CXX1104. We override android.ndkVersion
// back to 27 right after each project is evaluated but before AGP resolves the
// NDK, so ndk.dir and ndkVersion agree. Reflection avoids needing AGP classes on
// the root build-script classpath.
subprojects {
    // Skip projects that were already evaluated (e.g. :app via evaluationDependsOn);
    // those already pin ndkVersion themselves. For the rest (e.g. :jni) register an
    // afterEvaluate now (during root configuration), which runs before AGP's own
    // afterEvaluate NDK resolution.
    if (!state.executed) {
        afterEvaluate {
            val androidExt = extensions.findByName("android") ?: return@afterEvaluate
            runCatching {
                androidExt.javaClass
                    .getMethod("setNdkVersion", String::class.java)
                    .invoke(androidExt, "27.0.12077973")
            }
        }
    }
}

tasks.register<Delete>("clean") {
    delete(rootProject.layout.buildDirectory)
}
