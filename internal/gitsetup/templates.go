package gitsetup

// The files the Git tools write. They follow github/gitignore (Unity.gitignore
// and the Global templates) and gitattributes/gitattributes
// (Unity.gitattributes), with binary in place of Git LFS, which needs an
// extension and a server that supports it.

// Gitignore goes into the Unity project folder: its paths that start with /
// are relative to the folder the file is in.
const Gitignore = `# Unity: generated folders and files, rebuilt from Assets, Packages and ProjectSettings
/[Ll]ibrary/
/[Tt]emp/
/[Oo]bj/
/[Bb]uild/
/[Bb]uilds/
/[Ll]ogs/
/[Uu]ser[Ss]ettings/
/[Mm]emory[Cc]aptures/
/[Rr]ecordings/
.utmp/
*.log

# Unity: crash reports, crash recovery and auto-generated caches
sysinfo.txt
crashlytics-build.properties
/[Aa]ssets/_Recovery/
/[Aa]ssets/_Recovery.meta
/[Aa]ssets/[Ss]ceneDependencyCache*
/UIElementsSchema/

# Unity: builds
/*_BackUpThisFolder_ButDontShipItWithYourGame/
/*_BurstDebugInformation_DoNotShip/
*.apk
*.aab
*.obb
*.unitypackage
*.unitypackage.meta
*.app

# Unity packages: generated files
/[Aa]ssets/AddressableAssetsData/*/addressables_content_state.bin
/[Aa]ssets/AddressableAssetsData/*/addressables_content_state.bin.meta
/[Aa]ssets/AddressableAssetsData/link.xml
/[Aa]ssets/AddressableAssetsData/link.xml.meta
/[Aa]ssets/Addressables_Temp/
/[Aa]ssets/Addressables_Temp.meta
/[Aa]ssets/StreamingAssets/aa/
/[Aa]ssets/StreamingAssets/aa.meta
/ServerData/
/[Aa]ssets/GeneratedLocalRepo/
/[Aa]ssets/GeneratedLocalRepo.meta
/[Aa]ssets/Plugins/Android/**/*.gradle.backup*
/[Aa]ssets/Plugins/Android/**/local.properties
/[Aa]ssets/Resources/PerformanceTestRunInfo.json
/[Aa]ssets/Resources/PerformanceTestRunInfo.json.meta
/[Aa]ssets/Resources/PerformanceTestRunSettings.json
/[Aa]ssets/Resources/PerformanceTestRunSettings.json.meta
/[Aa]ssets/InitTestScene*.unity
/[Aa]ssets/InitTestScene*.unity.meta
/[Aa]ssets/Unity.VisualScripting.Generated/VisualScripting.Core/Property Providers/
/[Aa]ssets/Unity.VisualScripting.Generated/VisualScripting.Core/Property Providers.meta
/[Aa]ssets/Unity.VisualScripting.Generated/VisualScripting.Flow/UnitOptions.db
/[Aa]ssets/Unity.VisualScripting.Generated/VisualScripting.Flow/UnitOptions.db.meta

# Other tools that write into the project
/[Aa]ssets/**/*.blend1
/[Aa]ssets/**/*.blend1.meta
/[Aa]ssets/**/TDImportCache/
/[Aa]ssets/**/TDImportCache.meta
.gradle/
mono_crash.*
.dirstamp
tmpinst-dir.stamp

# IDEs: solutions and projects, which Unity generates
*.csproj
*.unityproj
*.sln
*.slnx
*.suo
*.user
*.userprefs
*.pidb
*.pidb.meta
*.booproj
*.svd
*.pdb
*.pdb.meta
*.mdb
*.mdb.meta
*.opendb
*.VC.db
*.tmp
.vsconfig
ExportedObj/

# IDEs: settings and caches
.idea/
.vscode/
.vs/
.fleet/
.consulo/
*.code-workspace
*.DotSettings.user
/[Aa]ssets/Plugins/Editor/JetBrains*
*.swp
*.swo
*~

# macOS
.DS_Store
.AppleDouble
.LSOverride
._*
.Spotlight-V100
.Trashes
.fseventsd
.TemporaryItems
.DocumentRevisions-V100

# Windows
Thumbs.db
Thumbs.db:encryptable
ehthumbs.db
ehthumbs_vista.db
[Dd]esktop.ini
$RECYCLE.BIN/
*.stackdump
*.lnk

# Linux
.directory
.fuse_hidden*
.Trash-*
.nfs*
`

// Gitattributes goes into the root of the repository.
const Gitattributes = `# Line endings: the repository keeps LF. Windows checkouts get CRLF, and git
# converts them back to LF on commit; macOS and Linux checkouts keep LF.
* text=auto

# Scripts that need their own line endings everywhere
*.sh   text eol=lf
*.bat  text eol=crlf
*.cmd  text eol=crlf
*.ps1  text eol=crlf

# Code
*.cs              text diff=csharp
*.shader          text
*.cginc           text
*.hlsl            text
*.compute         text
*.raytrace        text
*.uss             text diff=css
*.tss             text diff=css
*.uxml            text
*.json            text
*.asmdef          text
*.asmref          text
*.inputactions    text
*.shadergraph     text
*.shadersubgraph  text

# Unity YAML: scenes, prefabs and assets
*.unity               text
*.prefab              text
*.asset               text
*.meta                text
*.mat                 text
*.anim                text
*.controller          text
*.overrideController  text
*.mask                text
*.mixer               text
*.playable            text
*.preset              text
*.physicMaterial      text
*.physicsMaterial2D   text
*.lighting            text
*.spriteatlas         text
*.spriteatlasv2       text
*.terrainlayer        text
*.renderTexture       text
*.signal              text

# Assets Unity always saves as binary
LightingData.asset  binary
*.cubemap           binary

# Images
*.png   binary
*.PNG   binary
*.jpg   binary
*.JPG   binary
*.jpeg  binary
*.gif   binary
*.bmp   binary
*.tga   binary
*.TGA   binary
*.tif   binary
*.tiff  binary
*.psd   binary
*.PSD   binary
*.psb   binary
*.exr   binary
*.hdr   binary
*.iff   binary
*.pict  binary
*.webp  binary
*.ico   binary
*.ktx   binary
*.dds   binary

# Audio
*.wav   binary
*.WAV   binary
*.mp3   binary
*.ogg   binary
*.flac  binary
*.aif   binary
*.aiff  binary
*.m4a   binary
*.it    binary
*.mod   binary
*.s3m   binary
*.xm    binary
*.bank  binary

# Video
*.mp4   binary
*.mov   binary
*.webm  binary
*.avi   binary
*.wmv   binary
*.mpg   binary
*.mpeg  binary
*.ogv   binary
*.flv   binary
*.asf   binary
*.m4v   binary

# 3D models
*.fbx    binary
*.FBX    binary
*.obj    binary
*.blend  binary
*.blend1 binary
*.dae    binary
*.3ds    binary
*.max    binary
*.ma     binary
*.mb     binary
*.c4d    binary
*.skp    binary
*.stl    binary
*.ply    binary
*.lxo    binary
*.lws    binary
*.3dm    binary
*.ztl    binary
*.abc    binary
*.glb    binary
*.usdz   binary
*.vox    binary

# Fonts
*.ttf    binary
*.otf    binary
*.woff   binary
*.woff2  binary

# Archives
*.zip           binary
*.7z            binary
*.rar           binary
*.gz            binary
*.tar           binary
*.bz2           binary
*.unitypackage  binary

# Libraries and executables
*.dll    binary
*.so     binary
*.dylib  binary
*.a      binary
*.lib    binary
*.exe    binary
*.pdb    binary
*.aar    binary
*.jar    binary
*.apk    binary
*.aab    binary
*.ipa    binary

# Other binary data
*.pdf         binary
*.bytes       binary
*.skel.bytes  binary
*.reason      binary
*.rns         binary
`

// mergeBegin and mergeEnd fence the lines that send Unity YAML files to the
// merge driver. EnableMerge adds them at the end of .gitattributes, where
// they win over the lines above, and DisableMerge takes them out.
const (
	mergeBegin = "# >>> lazyunity: YAML merge tool (turn it on and off with g in lazyunity)"
	mergeEnd   = "# <<< lazyunity: YAML merge tool"
)

// mergePatterns are the Unity YAML files the driver merges.
var mergePatterns = []string{
	"*.unity", "*.prefab", "*.asset", "*.meta", "*.mat", "*.anim", "*.controller",
	"*.overrideController", "*.mask", "*.mixer", "*.playable", "*.preset",
	"*.physicMaterial", "*.physicsMaterial2D", "*.lighting", "*.spriteatlas",
	"*.spriteatlasv2", "*.terrainlayer", "*.renderTexture", "*.signal",
}
