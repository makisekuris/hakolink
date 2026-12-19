<div align="center">

![alt text](assets/Web/PNG/HakoLink-Lockup-Light-64px.png)

HakoLink is a file-sharing tool for local networks, built with Go and MyGo. From a web browser, devices on the same network can download files you share or send files to you through a receive link.

To share a file, drop it into the Share tab or click **添加共享**. Each file can have a lifetime in hours and a download limit. Set the download limit to 1 to allow one complete download.

Use the checklist icon in the Share toolbar to organize existing files into groups. Click the status badge to the left of **加入文件** and choose **全部共享** or **全部关闭** to control sharing for the whole group. Each file keeps its own link, limits and download history.

Turn on **分组链接** to share one page of downloadable files. Recipients can refresh the page to see changes. Closing the page leaves file links active. Reopening it restores access for previous recipients.

On the group page, choose **全部下载** for all listed files or **选择** to pick files. The browser downloads each original file separately and may ask for permission to download multiple files.

</div>

If you may need to downgrade, quit HakoLink and back up your data folder before creating the first group. Creating a group upgrades `history.json` to a format that earlier builds cannot read.

See the [landing page guide](web/landing/README.md) to run the product website locally or build the static site.

