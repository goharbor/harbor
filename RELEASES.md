# Versioning and Release
This document describes the versioning and release process of Harbor. It is a living document and is updated when the process changes.

## Releases
Harbor releases will be versioned using dotted triples, similar to [Semantic Version](http://semver.org/). For this specific document, we will refer to the respective components of this triple as `<major>.<minor>.<patch>`. The version number may have additional information, such as "-rc1,-rc2,-rc3" to mark release candidate builds for earlier access. Such releases will be considered as "pre-releases".

### Major and Minor Releases
Major and minor releases of Harbor will be branched from `main` when the release reaches to `RC(release candidate)` state. The branch format should follow `release-<major>.<minor>.0`. For example, once the release `v1.0.0` reaches to RC, a branch will be created with the format `release-1.0.0`. When the release reaches to `GA(General Available)` state, the tag with format `v<major>.<minor>.<patch>` and should be made with the command `git tag -s v<major>.<minor>.<patch>`. The release cadence is around 3 months, might be adjusted based on open source events, but will communicate it clearly.

### Patch releases
Patch releases are based on the major/minor release branch. The latest minor release gets a patch release about once a month to fix critical community and security issues. Patch releases for the two previous minor releases are on demand, driven by the severity of the issue to be fixed.

### Pre-releases
`Pre-releases:mainly the different RC builds` will be compiled from their corresponding branches. Please note that they are done to assist in the stabilization process, no guarantees are provided.

### Minor Release Support Matrix
Harbor supports the three most recent minor releases: the latest minor release (N) and the two minor releases before it (N-1 and N-2). When a new minor release is published, it becomes N and the previous N-2 release reaches end of life. See [Harbor releases](https://github.com/goharbor/harbor/releases) for the current version numbers.

| Minor release | Supported          | Patch releases               |
|---------------|--------------------|------------------------------|
| N (latest)    | :white_check_mark: | About once a month           |
| N-1           | :white_check_mark: | On demand, based on severity |
| N-2           | :white_check_mark: | On demand, based on severity |
| N-3 and older | :x:                | None                         |

### Upgrade path and support policy
The upgrade path for Harbor is (1) a patch release can always be upgraded to a later patch release of the same minor version. For example, 2.2.0 can be upgraded to 2.2.3. (2) A minor release supports upgrades only from the two previous minor releases. For example, 2.3.0 supports upgrades from 2.1.x and 2.2.x, but not from 2.0.x. To get from 2.0.x to 2.3.0, upgrade to 2.2.x first, then to 2.3.0.
The Harbor project maintains release branches for the three most recent minor releases. A minor release is maintained until the third minor release after it is published.

### Next Release
The activity for next release will be tracked in the [up-to-date project board](https://github.com/orgs/goharbor/projects/1). If your issue is not present in the corresponding release, please reach out to the maintainers to add the issue to the project board.

### Publishing a New Release

The following steps outline what to do when it's time to plan for and publish a release. Depending on the release (major/minor/patch), not all the following items are needed.

1. Prepare information about what's new in the release.
  * For every release, update the documentation for changes that have happened in the release. See the [goharbor/website](https://github.com/goharbor/website) repo for more details on how to create documentation for a release. All documentation for a release should be published by the time the release is out.
  * For every release, write release notes. See [previous releases](https://github.com/goharbor/harbor/releases) for examples of what to include in release notes.
  * For a major/minor release, write a blog post that highlights new features in the release. Plan to publish this on the same day as the release. Highlight the themes, or areas of focus, for the release. Some examples of themes are security, bug fixes, feature improvements. If there are any new features or workflows introduced in a release, consider writing additional blog posts to help users learn about the new features. Plan to publish these after the release date (all blogs don’t have to be published all at once).
1. Release a new version. Make the new version, docs updates, and blog posts available.
1. Announce the release and thank contributors. We should be doing the following for all releases.
  * In all messages to the community include a brief list of highlights and links to the new release blog, release notes, or download location. Also include shoutouts to community members contributions included in the release.
  * Send an email to the community via the [mailing list](https://lists.cncf.io/g/harbor-users)
  * Post a message in the Harbor [slack channel](https://cloud-native.slack.com/archives/CC1E09J6S)
  * Post to social media. Maintainers are encouraged to also post or repost from the Harbor account to help spread the word.
